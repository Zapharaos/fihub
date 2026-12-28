import { APP_BASE_HREF } from '@angular/common';
import { CommonEngine } from '@angular/ssr/node';
import compression from 'compression';
import express from 'express';
import helmet from 'helmet';
import { fileURLToPath } from 'node:url';
import { dirname, join, resolve } from 'node:path';
import { apiProxy } from './api-proxy';
import bootstrap from './src/main.server';
import { environment } from './src/environments/environment';
import type { ModelsAuthConfig } from './src/app/core/api';
import { REQUEST_AUTH_CONFIG, REQUEST_LANGUAGE, requestLanguage } from './src/app/core/config/first-render';
import { HAS_SESSION_COOKIE, hasSessionCookie } from './src/app/core/config/session-cookie';

/** Public pages, the same for every visitor without a session: each is rendered once per language, then kept in memory. */
const PUBLIC_PAGES = new Set(['/', '/auth', '/auth/register', '/auth/password', '/terms', '/privacy']);
/** How long the public settings of the API are kept (the browser checks them again anyway). */
const AUTH_CONFIG_TTL_MS = 10_000;

// The Express app is exported so that it can be used by serverless Functions.
export function app(): express.Express {
  const server = express();
  const serverDistFolder = dirname(fileURLToPath(import.meta.url));
  const browserDistFolder = resolve(serverDistFolder, '../browser');
  const indexHtml = join(serverDistFolder, 'index.server.html');

  const isProduction = process.env['NODE_ENV'] === 'production' || environment.production;

  // Hosts allowed to be used to build the SSR rendering URL (comma separated, e.g. "fihub.com,www.fihub.com")
  const allowedHosts = (process.env['ALLOWED_HOSTS'] || 'localhost,127.0.0.1')
    .split(',')
    .map((host) => host.trim().toLowerCase())
    .filter((host) => host.length > 0);
  const defaultHost = allowedHosts[0] ?? 'localhost';

  const commonEngine = new CommonEngine({ allowedHosts });

  // API URL, read at startup (empty = same origin as the UI, the reverse proxy routes /api to the backend)
  const apiUrl = (process.env['API_URL'] || environment.apiUrl || '').trim().replace(/\/+$/, '');
  let apiOrigin: string | undefined;
  try {
    apiOrigin = apiUrl ? new URL(apiUrl).origin : undefined;
  } catch {
    console.error(`Invalid API_URL "${apiUrl}": expected an absolute URL such as https://api.example.com`);
    process.exit(1);
  }

  server.disable('x-powered-by');

  // Optional built-in proxy: forwards /api to the backend, so that a single port serves the whole app
  // (API_PROXY_TARGET, e.g. http://fihub:8080). Without it, a reverse proxy must route /api to the backend.
  const apiProxyTarget = (process.env['API_PROXY_TARGET'] || '').trim();
  if (apiProxyTarget) {
    let target: URL;
    try {
      target = new URL(apiProxyTarget);
      if (target.protocol !== 'http:') throw new Error('http only');
    } catch {
      console.error(`Invalid API_PROXY_TARGET "${apiProxyTarget}": expected an http URL such as http://fihub:8080`);
      process.exit(1);
    }
    server.use('/api', apiProxy(target));
  }
  // After the API proxy, whose responses are compressed by the backend
  server.use(compression());
  server.set('view engine', 'html');
  server.set('views', browserDistFolder);

  server.use(helmet({
    contentSecurityPolicy: {
      useDefaults: false,
      directives: {
        defaultSrc: ["'self'"],
        baseUri: ["'self'"],
        objectSrc: ["'none'"],
        frameAncestors: ["'none'"],
        formAction: ["'self'"],
        scriptSrc: ["'self'"],
        // PrimeNG themes and Angular inject inline styles
        styleSrc: ["'self'", "'unsafe-inline'", 'https://fonts.googleapis.com'],
        // https: the admin may set an external image (e.g. the SSO provider icon)
        imgSrc: ["'self'", 'data:', 'blob:', 'https:', ...(apiOrigin ? [apiOrigin] : [])],
        fontSrc: ["'self'", 'data:', 'https://fonts.gstatic.com'],
        connectSrc: ["'self'", ...(apiOrigin ? [apiOrigin] : [])],
        ...(isProduction ? { upgradeInsecureRequests: [] } : {}),
      },
    },
    frameguard: { action: 'deny' },
    referrerPolicy: { policy: 'strict-origin-when-cross-origin' },
    // HSTS only in production (served over HTTPS)
    strictTransportSecurity: isProduction ? { maxAge: 31536000, includeSubDomains: true } : false,
    // Allow cross-origin images coming from the API
    crossOriginEmbedderPolicy: false,
  }));

  // Runtime configuration of the browser app (see src/app/core/config/api-url.ts), never cached
  const runtimeConfig = `window.__FIHUB_CONFIG__ = ${JSON.stringify({apiUrl: apiOrigin ? apiUrl : ''})};\n`;
  server.get('/config.js', (_req, res) => {
    res.type('application/javascript').set('Cache-Control', 'no-store').send(runtimeConfig);
  });

  // Serve static files from /browser
  server.use(express.static(browserDistFolder, {
    // Only the names holding a content hash can be cached for good: the others (translations, icons) keep their name when
    // their content changes, the browser must ask again
    setHeaders: (res, path) => {
      res.set('Cache-Control', /-[A-Z0-9]{8}\.\w+$/.test(path) ? 'public, max-age=31536000, immutable' : 'no-cache');
    },
    index: false,
    redirect: false,
  }));

  // Public settings of the API, for the sign-up and single sign-on buttons to be in the page from the start.
  // Unknown (null) when the API is behind a reverse proxy this server does not know, or does not answer.
  const authConfigOrigin = apiProxyTarget.replace(/\/+$/, '') || apiUrl;
  let authConfig: Promise<ModelsAuthConfig | null> = Promise.resolve(null);
  let authConfigReadAt = 0;
  const readAuthConfig = () => {
    if (authConfigOrigin && Date.now() - authConfigReadAt > AUTH_CONFIG_TTL_MS) {
      authConfigReadAt = Date.now();
      authConfig = fetch(`${authConfigOrigin}/api/v1/auth/config`, { signal: AbortSignal.timeout(1000) })
        .then((res) => (res.ok ? (res.json() as Promise<ModelsAuthConfig>) : null))
        .catch(() => null);
    }
    return authConfig;
  };

  // One page at a time: PrimeNG keeps the list of the styles written in a global (see main.server.ts)
  let lastRender: Promise<unknown> = Promise.resolve();
  const render = (options: Parameters<CommonEngine['render']>[0]): Promise<string> => {
    const html = lastRender.then(() => commonEngine.render(options));
    lastRender = html.catch(() => undefined);
    return html;
  };
  const publicPages = new Map<string, Promise<string>>();
  let publicPagesConfig = '';

  // All regular routes use the Angular engine (Express 5 / path-to-regexp v8 wildcard syntax)
  server.get('/{*splat}', async (req, res, next) => {
    const { protocol, originalUrl, baseUrl } = req;
    // Never trust the Host header blindly: only use it if it is in the allow-list
    const requestHost = (req.hostname || '').toLowerCase();
    const rawPort = req.get('host')?.split(':')[1];
    const port = rawPort && /^\d{1,5}$/.test(rawPort) ? rawPort : undefined;
    const host = allowedHosts.includes(requestHost)
      ? (port ? `${requestHost}:${port}` : requestHost)
      : defaultHost;

    const hasSession = hasSessionCookie(req.headers.cookie);
    const language = requestLanguage(req.headers.cookie, req.headers['accept-language']);
    const publicSettings = hasSession ? null : await readAuthConfig();
    const renderPage = (path: string) =>
      render({
        // No critical CSS inlining: it loads the stylesheet through an onload handler, blocked by the CSP
        inlineCriticalCss: false,
        bootstrap,
        documentFilePath: indexHtml,
        url: `${protocol}://${host}${path}`,
        providers: [
          { provide: APP_BASE_HREF, useValue: baseUrl },
          { provide: HAS_SESSION_COOKIE, useValue: hasSession },
          { provide: REQUEST_LANGUAGE, useValue: language },
          { provide: REQUEST_AUTH_CONFIG, useValue: publicSettings },
        ],
      });

    let page: Promise<string>;
    if (!hasSession && PUBLIC_PAGES.has(req.path)) {
      const settings = JSON.stringify(publicSettings);
      if (settings !== publicPagesConfig) {
        publicPagesConfig = settings;
        publicPages.clear();
      }
      const key = `${language} ${req.path}`;
      page = publicPages.get(key) ?? renderPage(req.path);
      publicPages.set(key, page);
      page.catch(() => publicPages.delete(key));
    } else {
      page = renderPage(originalUrl);
    }
    page
      .then((html) => res.vary('Cookie').vary('Accept-Language').send(html))
      .catch((err) => next(err));
  });

  return server;
}

function run(): void {
  const port = process.env['PORT'] || 4000;

  // Start up the Node server
  const server = app();
  server.listen(port, () => {
    console.log(`Node Express server listening on http://localhost:${port}`);
  });
}

run();

import type { RequestHandler } from 'express';
import { request as httpRequest } from 'node:http';
import { pipeline } from 'node:stream';

/** Forwards the requests to the backend. When one side is cut, the other one is closed too. */
export function apiProxy(target: URL): RequestHandler {
  return (req, res) => {
    // Append the peer address, like any proxy (the backend counts trusted proxies from the right)
    const forwardedFor = req.headers['x-forwarded-for'];
    const peer = req.socket.remoteAddress ?? '';
    const headers = {
      ...req.headers,
      'x-forwarded-for': forwardedFor ? `${forwardedFor}, ${peer}` : peer,
      'x-forwarded-proto': req.headers['x-forwarded-proto'] ?? req.protocol,
      'x-forwarded-host': req.headers['x-forwarded-host'] ?? req.headers.host,
    };
    const upstream = httpRequest({
      hostname: target.hostname,
      port: target.port || 80,
      method: req.method,
      path: req.originalUrl,
      headers,
    }, (response) => {
      res.writeHead(response.statusCode ?? 502, response.headers);
      // Unlike pipe(), closes the browser side when the backend stops midway, instead of leaving it waiting
      pipeline(response, res, () => undefined);
    });
    upstream.on('error', (err) => {
      if (res.destroyed) {
        return; // the browser left: nobody to answer
      }
      console.error(`API proxy error: ${err.message}`);
      if (res.headersSent) {
        res.destroy();
      } else {
        res.status(502).end();
      }
    });
    // The browser left before the end: the backend must not go on for nobody
    res.on('close', () => {
      if (!res.writableFinished) {
        upstream.destroy();
      }
    });
    req.pipe(upstream);
  };
}

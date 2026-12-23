import {randomBytes} from 'node:crypto';
import {defineConfig, devices} from '@playwright/test';

const API_PORT = '18080';
const UI_PORT = '4300';
/** Nothing listens there: the tests never depend on the price, exchange rate or bank providers */
const UNREACHABLE = 'http://127.0.0.1:9';

/**
 * End-to-end tests: the production build of the UI, its server and the real backend (npm run e2e).
 * The files are named *.e2e.ts, Jest runs the *.spec.ts.
 */
export default defineConfig({
  testDir: 'e2e',
  testMatch: '*.e2e.ts',
  fullyParallel: true,
  // the portfolio is computed in the background, slower on a busy machine
  timeout: 60_000,
  expect: {timeout: 15_000},
  forbidOnly: !!process.env['CI'],
  retries: process.env['CI'] ? 1 : 0,
  reporter: process.env['CI'] ? [['github'], ['html', {open: 'never'}]] : 'list',
  use: {
    ...devices['Desktop Chrome'],
    baseURL: `http://localhost:${UI_PORT}`,
    locale: 'en-US',
    timezoneId: 'Europe/Paris',
    trace: 'retain-on-failure',
  },
  webServer: [
    {
      command: 'go run ./cmd/fihub',
      cwd: '../backend',
      url: `http://127.0.0.1:${API_PORT}/readyz`,
      timeout: 300_000, // compiles the backend
      env: {
        FIHUB_APP_ENV: 'development',
        FIHUB_LOGGER_LEVEL: 'error',
        FIHUB_HTTP_SERVER_PORT: API_PORT,
        FIHUB_HTTP_SERVER_API_TRUSTED_PROXIES: '1',
        FIHUB_POSTGRES_HOST: '127.0.0.1',
        FIHUB_POSTGRES_PORT: '55433',
        FIHUB_POSTGRES_USER: 'postgres',
        FIHUB_POSTGRES_PASSWORD: 'e2e',
        FIHUB_POSTGRES_DB: 'postgres',
        FIHUB_REDIS_HOST: '127.0.0.1',
        FIHUB_REDIS_PORT: '56380',
        FIHUB_REDIS_PASSWORD: '',
        FIHUB_JWT_SIGNING_KEY: randomBytes(32).toString('hex'),
        FIHUB_ENCRYPTION_KEY: randomBytes(32).toString('base64'),
        // every test logs in from the same address
        FIHUB_LOGIN_RATE_LIMIT: '1000',
        FIHUB_PORTFOLIO_POLL_PERIOD: '1s',
        FIHUB_PRICING_YAHOO_BASE_URL: UNREACHABLE,
        FIHUB_PRICING_COINGECKO_BASE_URL: UNREACHABLE,
        FIHUB_FX_BASE_URL: UNREACHABLE,
        FIHUB_BANK_API_BASE_URL: UNREACHABLE,
      },
    },
    {
      command: 'node dist/fihub-ui/server/server.mjs',
      url: `http://localhost:${UI_PORT}/config.js`,
      env: {PORT: UI_PORT, API_PROXY_TARGET: `http://127.0.0.1:${API_PORT}`},
    },
  ],
});

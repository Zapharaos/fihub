import {execFileSync} from 'node:child_process';
import {createHmac, randomUUID} from 'node:crypto';
import {APIResponse, expect, Page} from '@playwright/test';

export interface TestUser {
  email: string;
  password: string;
  brokerId: string;
}

/**
 * Creates a user and a broker of its own, so that the tests can run in parallel and again on the same database.
 * In SQL: signing up needs a code sent by email, and creating a broker an administrator.
 */
export function createUser(): TestUser {
  const id = randomUUID();
  const user = {email: `${id}@e2e.test`, password: randomUUID(), brokerId: randomUUID()};
  execFileSync('docker', ['compose', '-f', 'e2e/compose.yml', 'exec', '-T', 'postgres',
    'psql', '-U', 'postgres', '-q', '-v', 'ON_ERROR_STOP=1'], {
    input: `SET client_min_messages = warning;
      SELECT pg_advisory_lock(1); -- CREATE EXTENSION fails when run twice at the same time
      CREATE EXTENSION IF NOT EXISTS pgcrypto;
      INSERT INTO users (id, email, password, updated_at) VALUES ('${id}', '${user.email}', crypt('${user.password}', gen_salt('bf')), NOW());
      INSERT INTO brokers (id, name) VALUES ('${user.brokerId}', 'Broker ${id}');`,
    stdio: ['pipe', 'ignore', 'inherit'],
  });
  return user;
}

/** Submits the login form. */
export async function submitLogin(page: Page, user: TestUser): Promise<void> {
  // The form drawn by the server is reset when Angular takes over: this request tells that it did
  const ready = page.waitForResponse('**/api/v1/auth/config');
  await page.goto('/auth');
  await ready;
  await page.getByLabel('Email').fill(user.email);
  await page.locator('#password').fill(user.password);
  await page.getByRole('button', {name: 'Connect'}).click();
}

export async function login(page: Page, user: TestUser): Promise<void> {
  await submitLogin(page, user);
  await expect(page).toHaveURL(/\/dashboard$/);
}

/** Calls the API with the session of the page. */
export async function post<T>(page: Page, path: string, data: unknown): Promise<T> {
  const response: APIResponse = await page.request.post(`/api/v1${path}`, {data, headers: {'X-Requested-With': 'fihub'}});
  expect(response.ok(), `POST ${path}: ${response.status()} ${await response.text()}`).toBe(true);
  return await response.json() as T;
}

export async function createAccount(page: Page, user: TestUser, name: string): Promise<string> {
  const account = await post<{id: string}>(page, '/account', {broker_id: user.brokerId, name, type: 'cto', currency: 'EUR'});
  return account.id;
}

export interface TestTransaction {
  date: string;
  type: 'BUY' | 'SELL';
  quantity: string;
  /** Total amount in EUR */
  price: string;
}

/** The assets are shared by every user: each test needs its own. */
export function newSymbol(): string {
  return `E2E${randomUUID().slice(0, 8).toUpperCase()}`;
}

/** Adds the transactions of an asset without price provider: it is valued at the price of its last transaction. */
export async function addTransactions(page: Page, accountId: string, symbol: string, transactions: TestTransaction[]): Promise<void> {
  const asset = await post<{id: string}>(page, '/asset', {symbol, name: symbol, type: 'stock', quote_currency: 'EUR', price_source: 'none'});
  for (const {date, type, quantity, price} of transactions) {
    await post(page, '/transaction', {account_id: accountId, asset_id: asset.id, date: `${date}T00:00:00Z`, transaction_type: type,
      quantity, price, currency: 'EUR', fee: '0', fee_currency: 'EUR'});
  }
}

/** Current 30 seconds step of the authenticator codes. */
export function totpStep(): number {
  return Math.floor(Date.now() / 30_000);
}

/** Code of an authenticator app (RFC 6238, SHA-1, 6 digits) for a base32 secret. */
export function totp(secret: string, step: number): string {
  const bits = [...secret.replace(/\s/g, '')].map(c => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0')).join('');
  const key = Buffer.from((bits.match(/.{8}/g) ?? []).map(byte => parseInt(byte, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(step));
  const mac = createHmac('sha1', key).update(counter).digest();
  const code = (mac.readUInt32BE(mac[19] & 0xf) & 0x7fffffff) % 1_000_000;
  return String(code).padStart(6, '0');
}

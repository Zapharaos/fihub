/** @jest-environment node */
/// <reference types="node" />
import express from 'express';
import { createServer, get, request, RequestListener, Server } from 'node:http';
import { AddressInfo } from 'node:net';
import { apiProxy } from './api-proxy';

describe('apiProxy', () => {
  const servers: Server[] = [];

  const listen = (handler: RequestListener): Promise<number> => new Promise((resolve) => {
    const server = createServer(handler).listen(0, '127.0.0.1', () => resolve((server.address() as AddressInfo).port));
    servers.push(server);
  });

  /** Starts a backend and the proxy in front of it, and returns the URL of the proxy. */
  const start = async (backend: RequestListener): Promise<string> => {
    const target = new URL(`http://127.0.0.1:${await listen(backend)}`);
    return `http://127.0.0.1:${await listen(express().use('/api', apiProxy(target)))}`;
  };

  afterEach(() => servers.splice(0).forEach((server) => {
    server.closeAllConnections();
    server.close();
  }));

  it('forwards the method, path, body and peer address, and the answer', async () => {
    const url = await start((req, res) => {
      let body = '';
      req.on('data', (chunk) => body += chunk).on('end', () => {
        res.writeHead(418, {'x-test': 'yes'});
        res.end(`${req.method} ${req.url} ${body} ${req.headers['x-forwarded-for']}`);
      });
    });
    const answer = await new Promise<string>((resolve, reject) => {
      const req = request(`${url}/api/v1/x?y=1`, {method: 'POST', headers: {'x-forwarded-for': '1.2.3.4'}}, (res) => {
        let body = `${res.statusCode} ${res.headers['x-test']} `;
        res.on('data', (chunk) => body += chunk).on('end', () => resolve(body));
      });
      req.on('error', reject).end('hello');
    });
    expect(answer).toBe('418 yes POST /api/v1/x?y=1 hello 1.2.3.4, 127.0.0.1');
  });

  it('stops the backend request when the browser leaves', async () => {
    let backendClosed!: () => void;
    const closed = new Promise<void>((resolve) => backendClosed = resolve);
    let client: ReturnType<typeof get>;
    const url = await start((_req, res) => {
      res.on('close', backendClosed);
      client.destroy();
    });
    client = get(`${url}/api/slow`).on('error', () => undefined);
    await closed;
  });

  it('cuts the browser side when the backend stops midway', async () => {
    const url = await start((_req, res) => {
      res.writeHead(200, {'content-length': '100'});
      res.write('part', () => res.destroy());
    });
    const complete = await new Promise<boolean>((resolve) => {
      get(`${url}/api/cut`, (res) => res.on('error', () => undefined).on('close', () => resolve(res.complete)).resume());
    });
    expect(complete).toBe(false);
  });

  it('answers 502 when the backend is down', async () => {
    jest.spyOn(console, 'error').mockImplementation(() => undefined);
    const url = await start(() => undefined);
    servers[0].close();
    const code = await new Promise((resolve) => get(`${url}/api/x`, (res) => resolve(res.statusCode)));
    expect(code).toBe(502);
  });
});

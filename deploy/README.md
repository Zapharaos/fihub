# Self-hosting fihub

Prebuilt images are published on GHCR (GitHub Container Registry). Nothing is built on your server: it runs fixed tags.

| Image | Content |
|---|---|
| `ghcr.io/zapharaos/fihub` | Backend (API and every service, one process) |
| `ghcr.io/zapharaos/fihub-migrate` | Database migrations of the **same version** |
| `ghcr.io/zapharaos/fihub-ui` | Web app (Angular SSR), also forwards `/api` to the backend |

Tags: `vX.Y.Z` for releases, `sha-<commit>` for every commit on `main`. There is no `latest`: always pin a version.

## Install

Requirements: Docker with Compose v2, and a reverse proxy with HTTPS in front of the app (the auth cookie is `Secure`).

```sh
git clone https://github.com/Zapharaos/fihub.git
cd fihub/deploy
cp .env.example .env && chmod 600 .env
openssl rand -base64 48   # for POSTGRES_PASSWORD, FIHUB_REDIS_PASSWORD, FIHUB_JWT_SIGNING_KEY, FIHUB_INTERNAL_SERVICE_TOKEN
openssl rand -base64 32   # for FIHUB_ENCRYPTION_KEY
```

Fill in `.env` (public URL, secrets, version), then:

```sh
./deploy.sh <version>   # a release tag, see the GitHub releases
```

The app listens on `FIHUB_PORT` (default `8080`) of `FIHUB_BIND_ADDRESS` (default `127.0.0.1`: this host only). Point
your reverse proxy to it. If the proxy runs on another machine, or in a container that goes through the host, set
`FIHUB_BIND_ADDRESS` to the private address it uses. Never expose this port to the internet: whoever bypasses the proxy
also bypasses the rate limits per IP address.

**Back up `FIHUB_ENCRYPTION_KEY` outside the server.** Without it the stored bank credentials cannot be read, even from a backup.

## How it starts

1. `postgres` and `redis` start and become healthy.
2. `migrate` applies the migrations of the deployed version once, then exits.
3. `fihub` starts only if the migrations succeeded.
4. `fihub-ui` starts once `fihub` is healthy, and serves the whole app (`/api` included) on one port.

## Update

```sh
./deploy.sh v0.4.2           # same tag for backend and UI
./deploy.sh v0.4.2 v0.4.1    # different UI tag
```

Each run first dumps the database to `backups/` (the last 20 are kept), records the current tags, then pulls and restarts.

## Roll back

```sh
./deploy.sh rollback                                   # previous tags
./deploy.sh restore backups/fihub-...-v0.4.1.sql.gz    # if the bad version migrated the database
```

Migrations are not reverted automatically: restore the dump taken right before the bad deployment.
Run `rollback` first, otherwise the bad version migrates the restored database again. A restore replaces the whole
database: everything recorded since the dump is lost. If it fails, the database is left unchanged.

## Configuration

- Everything in `config/fihub-monolith.toml` can be overridden from `.env` with the `FIHUB_` prefix
  (e.g. `FIHUB_LOGGER_LEVEL=info`). You never need to edit the TOML file.
- `FIHUB_TRUSTED_PROXIES`: number of proxies in front of the API, the UI included. With one reverse proxy it is `2`.
  Add 1 per extra proxy (tunnel, CDN). A wrong value breaks the per-IP rate limits (login, bank callback).
- Notification webhooks only reach public addresses. If you host the receiver on your own network, set
  `FIHUB_NOTIFICATION_ALLOW_PRIVATE_WEBHOOKS=true`: every user can then target the machines the container can reach.
- Bank connections (Enable Banking): declare `<FIHUB_PUBLIC_URL>/api/v1/bank/callback` as redirect URL in your
  Enable Banking application. This route must be reachable without any extra authentication layer.
- `postgres` and `redis` are pinned to a major version. Upgrading Postgres to a new major needs a dump and a restore.
  If you run an image auto-updater, exclude this stack: the tag in `.env` is the source of truth.

## Monitoring

Set `FIHUB_METRICS_TOKEN` (`openssl rand -hex 32`) to enable `GET /metrics`, in the Prometheus format. The UI does not
forward it: Prometheus must join the Docker network of the `fihub` container and call it directly.

```yaml
scrape_configs:
  - job_name: fihub
    authorization:
      credentials: <FIHUB_METRICS_TOKEN>
    static_configs:
      - targets: ["fihub:8080"]
```

`fihub_sync_runs_last_24h{status="error"}` counts the failed synchronizations, `fihub_price_age_days` is the age of the
oldest last price held, and `rate(fihub_portfolio_recompute_duration_seconds_sum[1h]) /
rate(fihub_portfolio_recompute_duration_seconds_count[1h])` is the average recomputation time.

Grafana: import [`grafana/fihub.json`](grafana/fihub.json) (**Dashboards > New > Import**) and pick the Prometheus data source.
The scrape job must be named `fihub`.

Without Prometheus, administrators are still notified, in the app and on their channels, when a price provider stops
answering for two daily refreshes in a row.

## Host-specific settings

`docker compose` automatically merges a `compose.override.yml` placed next to `compose.yml`. It is ignored by git:
put there what only concerns your server (reverse proxy labels and networks, no published port...). Example:

```yaml
services:
  fihub-ui:
    ports: !reset []          # reached through the reverse proxy network only
    networks: [proxy]
networks:
  proxy:
    external: true
```

## Private images

Only needed if you publish the images from a private fork: create a GitHub token (classic) with the `read:packages`
scope only, then `docker login ghcr.io -u <github-user>` with the token as password.

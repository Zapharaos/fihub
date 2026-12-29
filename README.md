![GitHub Release](https://img.shields.io/github/v/release/zapharaos/fihub)
![Backend](https://img.shields.io/github/actions/workflow/status/zapharaos/fihub/backend-golang.yml?label=backend)
![UI](https://img.shields.io/github/actions/workflow/status/zapharaos/fihub/ui-angular.yml?label=ui)
![GitHub License](https://img.shields.io/github/license/zapharaos/fihub)

# Fihub

Fihub is a self-hosted portfolio tracker. It brings together the transactions of all your brokers, banks, crypto
platforms and wallets in one place, then computes the value, performance, allocation and tax summaries of your wealth.
It also follows your income and spending, your property and loans, and your goals. Your data stays on your server.

![Fihub dashboard](ui/src/assets/screenshots/dashboard-dark.webp)

## Features

- **Accounts and brokers**: one place for every account, wallet and broker.
- **Imports**: CSV / XLSX files, with presets for common brokers and a mapping wizard for the rest.
- **Automatic sync**: brokers and crypto platforms, plus bank accounts through Enable Banking (bring your own key).
- **Dashboard and analysis**: value, performance, allocation by asset class, country and account, sale simulation.
- **Cash flow**: income and spending by category, budgets with alerts, recurring payments, PDF and Excel reports.
- **Net worth**: property and loans next to your accounts.
- **Goals**: amounts to reach, what you save each month, and the estimated date.
- **Tax**: yearly summaries to help fill in your tax return (French rules), accounts held outside France included.
- **Security**: two-factor authentication (TOTP), single sign-on (OpenID Connect), sessions and audit log.
- **Languages**: English and French.

## Quick start (Docker)

Requirements: Docker with Compose v2, and a reverse proxy with HTTPS in front of the app.

```sh
git clone https://github.com/Zapharaos/fihub.git
cd fihub/deploy
cp .env.example .env && chmod 600 .env   # then fill in the secrets and the version
./deploy.sh <version>                    # a release tag, see the GitHub releases
```

The full guide (images, configuration, backups, upgrades) is in [deploy/README.md](deploy/README.md).

## Repository layout

| Folder | Content |
|---|---|
| [`backend/`](backend/README.md) | Go services (API gateway, auth, portfolio, sync, ...), PostgreSQL migrations |
| [`ui/`](ui/README.md) | Angular web app with server-side rendering, user guide |
| [`deploy/`](deploy/README.md) | Self-hosting with the prebuilt images: Docker Compose, deploy, backup and rollback script |

Each folder has its own README with the development setup.

## User guide

[ui/docs/user-guide](ui/docs/user-guide/README.md), also available in the app under **Help**.

## Earlier history

Fihub started as two repositories, now archived. The full code history is in this one, but their issues and pull
requests stay there: [fihub-backend](https://github.com/Zapharaos/fihub-backend/pulls?q=is%3Apr) and
[fihub-ui](https://github.com/Zapharaos/fihub-ui/pulls?q=is%3Apr). A `#123` in a commit older than the move refers to
those repositories, not to this one.

## License

[MIT](LICENSE)

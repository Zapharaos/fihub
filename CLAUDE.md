# Instructions for AI agents

Fihub is a self-hosted portfolio tracker. This monorepo holds:

| Folder | Content | Run commands from |
|---|---|---|
| `backend/` | Go services, PostgreSQL migrations, protobuf, Swagger annotations | `backend/` (`make ...`, `go ...`, `goose ...`) |
| `ui/` | Angular 21 web app with SSR, user guide in `ui/docs/user-guide` | `ui/` (`npm ...`) |
| `deploy/` | Self-hosting with the prebuilt GHCR images (`compose.yml`, `deploy.sh`) | `deploy/` |
| `.github/` | CI: `backend-*.yml` and `ui-*.yml`, each limited to its folder; Dependabot | n/a |

Read `backend/CLAUDE.md` or `ui/CLAUDE.md` before working in that folder.

## Rules that span both folders

- **API changes land in one PR with the UI client.** When an endpoint or a swag annotation changes, regenerate the
  spec and the Angular client from `backend/` (`make swagger-init swagger-gen`, see `backend/CLAUDE.md`) and commit
  `ui/src/app/core/api` in the same PR. Never write that client by hand.
- **English only** in code, comments, commit messages, READMEs and docs. French exists only as a translation.
- **Translations: English and French only.** A new UI string goes into both `ui/src/assets/i18n/en.json` and
  `fr.json`; a new backend message into both `backend/config/translations/messages.en.yaml` and `messages.fr.yaml`.
- **User guide:** English in `ui/docs/user-guide/`, French translation in `ui/docs/user-guide/fr/` with the same file
  names. Update both when a feature changes. In-app help is served at `/help/<slug>` (see
  `ui/src/app/modules/help/help-chapters.ts`).
- **Self-hosting changes** (new env var, new service, new required secret) also update `deploy/compose.yml`,
  `deploy/.env.example` and `deploy/README.md`.
- The Go module path stays `github.com/Zapharaos/fihub-backend`; do not rename it.

# ante-app

A monitoring system for the responsible-gambling team of a casino group. Licensed brands send player game events; the system scores each player's recent behaviour and returns the score with its top three reasons for a human to review. It exists to test whether a model finds loss-chasing players earlier than today's fixed rules. The score is a signal for review, not a diagnosis.

University group project (TSI/UWE MSc, AI Group Project UFCE7W-18-M). Components: a Go API, a Python scorer (FastAPI) and a React dashboard. The architecture is described in [ante-docs](https://github.com/ante-rg/ante-docs/blob/main/app/architecture.md).

## Prerequisites

- Go 1.27
- Node 24 and npm
- uv (Python 3.12 is managed by uv)
- Docker (needed for `make dev` and `make up`; database tests skip locally without Docker and run in CI)

## Common commands

```
make dev    # Postgres and scorer in Docker, API and web locally; web on the Vite port, proxying to :8080
make up     # full stack in Docker, built from source, on :8080
make test   # Go, Python and web tests
make lint   # golangci-lint, ruff, Biome and tsc
make gen    # regenerate code from openapi.yaml and the sqlc queries
make artifacts                 # synthetic artifacts/dummy-v0 (git-ignored)
make load MODEL=dummy-v0       # load artifacts/<version> into the local database
```

`openapi.yaml` is the API contract: change it first, run `make gen`, then implement.

See [CLAUDE.md](CLAUDE.md) for the project rules and conventions.

## Load artifacts on the server

The server database is not reachable from outside. Before copying the new `deploy/docker-compose.yml` to the server, set `POSTGRES_PORT=5434` in the server's `.env` (5432 is taken there), otherwise postgres fails to start. Open an SSH tunnel to its loopback-only Postgres port (5434 on the server) and run the loader through it:

```
ssh -i ~/.ssh/ante_server -N -L 15432:127.0.0.1:5434 <user>@<server>
make load MODEL=<version> DATABASE_URL='postgres://postgres:<password>@localhost:15432/postgres?sslmode=disable'
```

The password is in the server's `.env` and never goes into the repository.

The database holds one dataset at a time: loading a folder removes players that are not in it. Reviews and brand API keys stay. Once a review exists, loading a folder with another `day_zero` is refused.

## Server

The app runs on the team server with Docker Compose, behind the Cloudflare Tunnel that already runs on the host.

| What | Where |
| --- | --- |
| Dashboard | `https://ante.stishkovskyi.com` (Cloudflare Access, team emails) → `127.0.0.1:8180` |
| Watchtower HTTP API | `https://ante-deploy.stishkovskyi.com` (Cloudflare Access, service token only) → `127.0.0.1:8181` |
| Compose files | `~/ante/docker-compose.yml` and `~/ante/.env` (mode 600) on the server |
| Tunnel config | `/etc/cloudflared/config.yml`, tunnel `myserver`, systemd unit `cloudflared` |

Every green push to `main` runs `publish` and then `deploy` in `ci.yml`. `deploy` calls Watchtower's `POST /v1/update`, then polls `/healthz` until `version` equals the commit SHA. It needs:

- secrets `CF_ACCESS_CLIENT_ID`, `CF_ACCESS_CLIENT_SECRET` (the Access service token) and `WATCHTOWER_TOKEN` (the value in `~/ante/.env`);
- variables `APP_URL` and `DEPLOY_URL`.

Runbook:

```
cd ~/ante
docker compose ps                 # state of postgres, api, scorer, watchtower
docker compose logs -f api        # API logs
docker compose pull && docker compose up -d   # manual deploy of :latest
```

Before you merge a change that brings migration 00006 (the weekly queue), the `reviews` table on the server must be empty:

```
cd ~/ante
docker compose exec postgres psql -U postgres -tAc 'SELECT count(*) FROM reviews'
```

The migration stops if reviews exist, and then `api` does not start. In that case run the previous image: in `~/ante/docker-compose.yml` set the `api` image to `ghcr.io/ante-rg/ante-app:<previous commit SHA>` and run `docker compose up -d api`. The database is still at version 5, so the previous image works with it. Set the tag back to `:latest` when the reviews are dealt with.

`deploy` only swaps images. A change to `deploy/docker-compose.yml` has to be copied to `~/ante/` by hand, followed by `docker compose up -d`. `.env` is created once on the server with `openssl rand -hex 24` for the database password and is never committed.

`api` needs `CF_ACCESS_TEAM_DOMAIN` and `CF_ACCESS_AUD` in `~/ante/.env` (see `deploy/.env.example`) and exits on boot without them. Watchtower reuses the old container's environment, so after adding them copy the compose file and run `docker compose up -d api` before the next deploy. Then open `/api/v1/model` through Access: 501 means sign-in works, 401 means the team domain or AUD is wrong (`docker compose logs api | grep "auth rejected"`).

Brand ingest keys: issue a key from your laptop through the same SSH tunnel as the loader: `make apikey OPERATOR=P3 DATABASE_URL='postgres://postgres:<password>@localhost:15432/postgres?sslmode=disable'`. The key is printed once and only its hash is stored; running it again replaces the key, and the old one stops working.

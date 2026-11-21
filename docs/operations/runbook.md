# Operations runbook

## Ports

| Service | Host port (compose) | Container port |
| --- | --- | --- |
| Frontend (nginx) | `${CF_FRONTEND_PORT:-8080}` | 80 |
| API | `${CF_HTTP_PORT:-8081}` | 8080 |
| Postgres | not published | 5432 |
| Redis | not published | 6379 |
| Engine gRPC | not published | 50051 |

Local development uses API `:8080` and Vite `:5173`.

## Configuration

| Variable | Default | Notes |
| --- | --- | --- |
| `CF_ENV` | `development` | `production` rejects placeholder JWT secrets |
| `CF_HTTP_ADDR` | `:8080` | API listener |
| `CF_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `CF_DATABASE_URL` | required | Postgres DSN |
| `CF_REDIS_ADDR` | `localhost:6379` | |
| `CF_REDIS_PASSWORD` | empty | Required if Redis uses `requirepass` |
| `CF_JWT_SECRET` | required | At least 32 characters |
| `CF_JWT_TTL` | `1h` | Session lifetime |
| `CF_ENGINE_ADDR` | `localhost:50051` | gRPC endpoint |
| `CF_ENGINE_TIMEOUT` | `5s` | Per-call timeout |
| `CF_AUTO_MIGRATE` | `true` | Apply embedded migrations at startup |
| `CF_CORS_ORIGINS` | localhost origins | Comma-separated allowlist |
| `CF_RATE_LIMIT_PER_MIN` | `20` | Auth attempts per IP per minute |
| `CF_BOOTSTRAP_ADMIN_EMAIL` | empty | Optional first admin |
| `CF_BOOTSTRAP_ADMIN_PASSWORD` | empty | 12+ characters |

## Start and stop

```bash
cp .env.example .env    # edit secrets first
make up                 # build and start everything
make ps                 # status
make logs               # follow logs
make down               # stop, keep volumes
```

`make up` builds the Rust engine, Go API and frontend. The first build takes
several minutes because it downloads crates and npm packages.

If the current shell has not picked up docker group membership, prefix
commands: `sg docker -c "make up"`.

## Health checks

```bash
curl -fsS http://localhost:8081/healthz
curl -fsS http://localhost:8081/readyz | jq
curl -fsS http://localhost:8080/healthz   # through nginx
```

`/readyz` returns `503` only when Postgres or Redis is unavailable. The engine
is reported separately; the API stays ready if the engine restarts.

## Migrations

- SQL lives in `backend/migrations/` and is embedded into the API binary.
- On startup with `CF_AUTO_MIGRATE=true`, the API takes a Postgres advisory
  lock and applies pending migrations in order.
- To apply manually, run the API once with `CF_AUTO_MIGRATE=true`; there is no
  separate migration binary in milestone 1.
- Never edit an applied migration; add a new numbered file.

## Bootstrap administrator

Set both variables and restart the API:

```bash
CF_BOOTSTRAP_ADMIN_EMAIL=admin@example.com
CF_BOOTSTRAP_ADMIN_PASSWORD=a-long-unique-password
```

The account is created if missing, or granted `admin` if it already exists. The
password is never reset.

## Backups

Postgres data lives in the `cloudforge_postgres-data` volume.

```bash
sg docker -c "docker exec cloudforge-postgres-1 \
  pg_dump -U cloudforge -d cloudforge -Fc" > cloudforge.dump
```

Restore into a fresh stack:

```bash
sg docker -c "docker exec -i cloudforge-postgres-1 \
  pg_restore -U cloudforge -d cloudforge --clean --if-exists" < cloudforge.dump
```

Redis holds only rate-limit counters and can be flushed safely.

## Reset local data

```bash
make down
sg docker -c "docker volume rm cloudforge_postgres-data cloudforge_redis-data"
make up
```

This deletes users and progress. It is irreversible.

## Logs and metrics

```bash
make logs
sg docker -c "docker compose -f deployments/compose/docker-compose.yml logs api"
curl -fsS http://localhost:8081/metrics | grep cloudforge
```

Useful series:

- `cloudforge_http_requests_total{status=~"5.."}`
- `cloudforge_http_request_duration_seconds`
- `cloudforge_engine_up`

Every response has `X-Request-Id`; include it when tracing a failure. The API
propagates the same ID to the engine in gRPC metadata.

## Troubleshooting

### `readyz` reports `postgres: unavailable`

- Check `make ps` and Postgres logs.
- Confirm `POSTGRES_PASSWORD` matches the password inside `CF_DATABASE_URL`
  used by the API. In compose the DSN is built from `POSTGRES_PASSWORD`; if you
  override only one, authentication fails.

### `readyz` reports `redis: unavailable`

- Confirm `CF_REDIS_PASSWORD` matches the password passed to `redis-server`.
- `redis-cli` health checks use `REDISCLI_AUTH`; a mismatch shows
  `NOAUTH Authentication required` in Redis logs.

### Engine shows unavailable

- `sg docker -c "docker compose -f deployments/compose/docker-compose.yml logs network-engine"`
- Confirm the engine listens on `0.0.0.0:50051` and the API uses
  `network-engine:50051`.
- The engine health check uses `nc`; if the container is up but `nc` is
  missing, rebuild the image.

### `net_admin: false`

The container lacks `CAP_NET_ADMIN`, or the engine was started without it.
Compose grants the capability. Real network mutation is disabled until it is
present; validation and inspection still work.

### KVM / VM labs fail

Check the host:

```bash
ls -l /dev/kvm
grep -cE '(vmx|svm)' /proc/cpuinfo
```

CloudForge reports VM provisioning as unsupported when KVM is absent. This is
expected on the current development host and is not a bug.

### Auth returns `429`

The per-IP fixed window is exhausted. Wait for `Retry-After` seconds or raise
`CF_RATE_LIMIT_PER_MIN` for local testing.

### Login returns `503 RATE_LIMITER_UNAVAILABLE`

Redis is down. The API fails closed for auth rather than disabling throttling.
Restore Redis and retry.

### Frontend loads but API calls fail

- In compose, confirm nginx is proxying to the `api` service and the API is
  healthy.
- In development, confirm Vite's proxy target (`localhost:8080`) matches
  `CF_HTTP_ADDR`.
- Check the browser console for the request ID, then search API logs.

## Upgrade procedure

1. Back up Postgres.
2. Pull or build the new images.
3. `make up` (migrations run automatically).
4. Check `/readyz`, `/metrics` and the dashboard.
5. If a migration fails, stop the stack and restore the backup before retrying.

## Resource notes

- The stack is comfortable in about 1.5-2 GiB of RAM when idle.
- The Rust release build is the slowest part of the first `make up`.
- Engine operations are local; no external network access is required beyond
  image and dependency downloads.

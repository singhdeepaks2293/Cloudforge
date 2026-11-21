# CloudForge

CloudForge is a local-first cloud engineering lab: a Go control plane, a Rust
infrastructure engine, and a React dashboard that run on one machine. It is
built for practising cloud concepts without a cloud bill, and for learning how
control planes, network models, and infrastructure engines fit together.

**Status: Milestone 1.** Authentication, the dashboard, provider/capability
reporting, readiness checks, and network-topology validation are implemented
end to end. Lab provisioning, the curriculum, and KVM-backed workloads are
later milestones and are reported as unsupported rather than simulated.

## What works today

- Email/password accounts with Argon2id hashing and HS256 JWT sessions.
- Postgres-backed users, roles, quotas, audit events, and dashboard state.
- Redis-backed fixed-window rate limiting on registration and login.
- A Rust gRPC engine exposing health, engine info, and real CIDR/subnet
  validation, with honest `UNIMPLEMENTED` responses for operations that do not
  exist yet.
- A React dashboard that renders live control-plane and engine state, including
  per-capability fidelity and limitations.
- Prometheus metrics, structured logs, request IDs, and readiness probes.

## Architecture

```
Browser ──▶ React dashboard ──▶ Go API (chi, pgx, Redis)
                                   │
                                   ├──▶ PostgreSQL (state, migrations)
                                   ├──▶ Redis (rate limits)
                                   └──▶ gRPC ──▶ Rust engine
                                                   ├── CIDR/subnet validation
                                                   ├── host/engine inspection
                                                   └── future: netns, KVM, Docker
```

The control plane owns user-facing state and policy. The engine owns
host-level operations and reports the fidelity of everything it can do. The
protobuf contract lives in `proto/cloudforge/v1`.

## Quick start (Docker Compose)

Requirements: Docker with Compose v2. KVM is **not** required for this
milestone.

```bash
cp .env.example .env
# Replace the CHANGE_ME values in .env (at minimum CF_JWT_SECRET and passwords).
make up
```

Open <http://localhost:8080> and create an account. The API is published on
<http://localhost:8081>; nginx proxies `/api`, `/healthz`, `/readyz`, and
`/metrics` from the frontend container so the browser uses same-origin
requests.

To seed an administrator, set both variables in `.env` before `make up`:

```dotenv
CF_BOOTSTRAP_ADMIN_EMAIL=admin@example.com
CF_BOOTSTRAP_ADMIN_PASSWORD=a-long-unique-password
```

The password must be at least 12 characters. Bootstrap never resets an existing
user's password; it only creates the account or grants the `admin` role.

Stop the stack with `make down`. Data lives in the `cloudforge_postgres-data`
and `cloudforge_redis-data` volumes and survives restarts.

## Local development

Prerequisites: Go 1.25, Rust 1.100, Node 24, PostgreSQL 16, Redis 7, and
`protoc` if you change the protobuf files.

```bash
# Terminal 1 — engine
cd rust-network-engine
cargo run -p cloudforge-grpc-server

# Terminal 2 — API (expects Postgres and Redis on localhost)
cd backend
export CF_DATABASE_URL='postgres://cloudforge:cloudforge_dev_password@localhost:5432/cloudforge?sslmode=disable'
export CF_REDIS_ADDR='localhost:6379'
export CF_JWT_SECRET='dev-only-jwt-secret-0123456789abcdef0123456789abcdef'
export CF_ENGINE_ADDR='localhost:50051'
GOTOOLCHAIN=local go run ./cmd/api

# Terminal 3 — dashboard (proxies to localhost:8080)
cd frontend
npm install
npm run dev
```

The Vite dev server runs on <http://localhost:5173>. Its proxy targets the API
on port 8080, which is the API's default local listener.

## Tests and checks

```bash
make verify
```

This runs `go vet`, Go tests, Rust workspace tests, the frontend type-check and
production build, ESLint, and Vitest. Individually:

```bash
make backend-test engine-test frontend-test frontend-lint frontend-build
```

## API surface

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| GET | `/healthz` | no | Liveness |
| GET | `/readyz` | no | Postgres, Redis, engine readiness |
| GET | `/metrics` | no | Prometheus metrics |
| GET | `/api/v1/system/info` | no | Build and runtime identity |
| POST | `/api/v1/auth/register` | no | Create account and session |
| POST | `/api/v1/auth/login` | no | Create session |
| GET | `/api/v1/auth/me` | bearer | Current user |
| GET | `/api/v1/dashboard` | bearer | Quota, labs, courses, activity |
| GET | `/api/v1/system/engine` | bearer | Engine identity and capabilities |
| GET | `/api/v1/system/providers` | bearer | Provider capability registry |
| POST | `/api/v1/network/validate` | bearer | Validate networks and subnets |

Full request and response examples are in `docs/api/reference.md`.

## Capability honesty

Every engine and provider capability carries a fidelity value: `REAL`,
`PARTIAL`, `API_EMULATED`, `SIMULATED`, or `UNSUPPORTED`. Unsupported
operations return gRPC `UNIMPLEMENTED` with a structured error and are shown as
unsupported in the dashboard. CloudForge never reports a simulated lab as
provisioned.

This host has no `/dev/kvm`, so KVM-backed virtual machines cannot run here.
The engine reports the absence instead of pretending. A KVM-capable host is
documented as a deployment requirement for the compute milestone.

## Repository layout

```
proto/                     Protobuf contracts
backend/                   Go API, auth, store, engine client, migrations
rust-network-engine/       Rust engine workspace (engine-core, grpc-server)
frontend/                  React + Vite + Tailwind dashboard
deployments/compose/       Docker Compose stack
docs/                      Architecture, API, security, operations
infrastructure/            Docker, KVM, networking, monitoring placeholders
scripts/                   Operational scripts
```

## Documentation

- [Architecture](docs/architecture/overview.md)
- [API reference](docs/api/reference.md)
- [Security model](docs/security/model.md)
- [Operations runbook](docs/operations/runbook.md)

## License

See [LICENSE](LICENSE).

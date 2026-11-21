# Architecture

CloudForge is split into a control plane and an infrastructure engine. The
split exists so that user state, policy and audit never depend on host-level
privileges, and so that host operations can be tested and reported independently.

## Components

### Go control plane (`backend/`)

- HTTP API built on chi.
- PostgreSQL is the source of truth for users, roles, quotas, lab sessions,
  course progress, achievements and audit events.
- Redis stores short-lived rate-limit counters.
- A gRPC client talks to the Rust engine with bounded timeouts and request-ID
  propagation.
- Embedded SQL migrations run at startup behind a Postgres advisory lock.
- Graceful shutdown drains HTTP, closes the database pool and the engine
  connection.

### Rust engine (`rust-network-engine/`)

- `engine-core` holds pure domain logic: CIDR parsing, subnet allocation and
  network validation. It has no database and no HTTP server.
- `grpc-server` exposes the `NetworkEngine` service, reads host facts from
  `/proc`, registers the standard gRPC health service, and shuts down on
  `SIGINT`/`SIGTERM`.
- Unimplemented operations return `UNIMPLEMENTED` with structured metadata:
  `x-cloudforge-error-code`, `x-cloudforge-operation`,
  `x-cloudforge-fidelity=UNSUPPORTED`, `x-cloudforge-retryable=false`.

### React dashboard (`frontend/`)

- React 19, TypeScript, Vite, Tailwind CSS v4.
- TanStack Query for server state; Zustand for the persisted session.
- The API base is relative by default. nginx (compose) or the Vite proxy (dev)
  forwards `/api` to the Go API, so the browser never needs a second origin.

## Request lifecycle

1. nginx or the Vite proxy forwards the request to the Go API.
2. Middleware assigns a request ID, applies real-IP handling, logging, panic
   recovery, a timeout, CORS and metrics.
3. Auth routes pass through a Redis fixed-window limiter scoped per IP.
4. Protected routes validate the bearer JWT, reload the user and re-check the
   account status on every request.
5. Handlers validate input, call the store or engine client, and write a JSON
   envelope with the request ID on errors.
6. Audit-worthy actions append to `audit_logs`.

## Persistence

The initial schema covers the full product shape, not only milestone 1:
roles, users, courses, lessons, lab definitions, host agents, lab sessions,
lab resources and relationships, validations, submissions, emulator instances,
progress, achievements, XP, audit logs, Terraform runs, terminal sessions,
network topologies and allocations, provider capabilities and resource quotas.

Milestone 1 reads and writes: `users`, `user_roles`, `roles`, `audit_logs`,
`resource_quotas`, `courses`, `course_enrollments`, `lessons`, `user_progress`,
`lab_sessions`, `lab_events`, `achievements`, `user_achievements` and
`provider_capabilities`. Other tables are ready for later milestones.

## Fidelity model

`Fidelity` is a protobuf enum shared by engine and provider capabilities:

| Value | Meaning |
| --- | --- |
| `REAL` | Performs the actual operation on the host. |
| `PARTIAL` | Implements part of the operation; limitations are listed. |
| `API_EMULATED` | Emulates an API response without the real backend. |
| `SIMULATED` | Models behaviour without touching the host. |
| `UNSUPPORTED` | Declared for honesty; calls fail closed. |

The rule is simple: if CloudForge cannot do the real thing, it says so. A
validation result is computed from real CIDR arithmetic. A KVM request on a
host without `/dev/kvm` is rejected, not faked.

## Engine RPC surface

Implemented in milestone 1:

- `GetEngineInfo` — version, kernel, privilege flags, active labs, resources,
  and the capability list.
- `ValidateNetwork` — checks CIDR syntax, subnet containment and overlaps.
- gRPC health (`grpc.health.v1.Health`).

Declared but unimplemented: network/subnet/namespace/bridge/veth/address/route/
firewall/NAT creation and deletion, `InspectTopology`, `InjectFault`,
`CollectTelemetry` and `CleanupLab`. The engine advertises these as
`UNSUPPORTED` so clients can render an accurate picture.

## Key decisions

- **Control plane never executes host commands.** All privileged work belongs to
  the engine, which keeps the API unprivileged.
- **Postgres is authoritative.** The engine keeps only in-memory runtime state;
  a restart loses no durable product state.
- **Fail closed on unsupported operations.** Typed errors beat optimistic
  placeholders.
- **One origin in the browser.** nginx and the dev proxy avoid CORS complexity
  and keep tokens same-origin.
- **Migrations embedded in the binary.** A fresh container can initialize its
  own schema without an external migration job.
- **No KVM requirement for milestone 1.** The host limitation is documented and
  surfaced, not hidden.

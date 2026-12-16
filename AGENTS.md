# AGENTS.md — CloudForge

Guidance for any AI agent or contributor working in this repo.
Keep this file under 200 lines. Detail lives in `README.md` and
`docs/` — read the relevant doc before changing an area.

## What CloudForge is

A local-first cloud engineering lab: a Go control plane, a Rust
infrastructure engine, and a React dashboard running on one machine,
for practising cloud concepts without a cloud bill and learning how
control planes, network models, and infrastructure engines fit
together. The control plane owns user-facing state and policy; the
engine owns host-level operations and reports the fidelity of
everything it can do.

## Repo map

- `backend/` — Go API (chi, pgx, Redis): `cmd/`, `internal/`,
  `migrations/`, Dockerfile. Auth, store, engine client.
- `rust-network-engine/` — Rust engine workspace (engine-core,
  grpc-server): health, engine info, CIDR/subnet validation today;
  netns/KVM/Docker are later milestones.
- `frontend/` — React + Vite + Tailwind dashboard.
- `proto/` — protobuf contracts (`proto/cloudforge/v1`); the contract
  between control plane and engine.
- `deployments/compose/` — Docker Compose stack (Postgres, Redis,
  engine, API, frontend).
- `docs/` — architecture, API reference, security model, operations.

## Build, test, run

```bash
cp .env.example .env   # replace CHANGE_ME values first
make up                # full stack: dashboard :8080, API :8081
make down              # stop; data volumes are kept
make verify            # go vet + Go tests + Rust tests + frontend
                       # type-check/build + ESLint + Vitest (pre-push gate)
make backend-test engine-test frontend-test frontend-lint frontend-build
make proto             # regenerate Go/Rust stubs after proto changes
make fmt               # format Go and Rust sources
```

Local dev without Compose needs Go, Rust, Node, PostgreSQL, Redis
(and `protoc` for proto changes) — see README "Local development".
GUI changes are verified in the browser: open the dashboard, screenshot
the flow, click through it. Containers-up is not "the UI works".

## Non-negotiable rules

1. **One milestone at a time.** Build only the current milestone,
   completely and verified. Later-milestone work (lab provisioning,
   curriculum, KVM workloads) is not started early and never stubbed
   in as if it works.
2. **No placeholder files.** Every file in the repo is real, used, and
   maintained. Do not create empty scaffolds, TODO-only modules, or
   directories for future milestones.
3. **Capability honesty.** Every engine/provider capability carries a
   fidelity value: `REAL`, `PARTIAL`, `API_EMULATED`, `SIMULATED`, or
   `UNSUPPORTED`. Unsupported operations return gRPC `UNIMPLEMENTED`
   with a structured error and show as unsupported in the dashboard.
   Never report a simulated lab as provisioned; if the host lacks
   `/dev/kvm`, report the absence instead of pretending.
4. **Never modify firewall or host network configuration** without the
   owner's explicit confirmation for that specific change. State the
   current config and the exact change first. This includes KVM/host
   networking setup for future milestones.
5. **Control plane / engine boundary.** User state, auth, quotas, and
   policy live in the Go control plane (Postgres). Host operations
   live in the Rust engine behind the protobuf contract. Neither side
   reaches around the contract.
6. **Auth and secrets.** Argon2id password hashing, JWT sessions,
   Redis rate limiting on register/login. Secrets come from `.env`
   (never committed with real values); never hardcode, log, or echo a
   credential. Bootstrap admin only creates/grants — it never resets
   an existing user's password.
7. **No hardcoded values.** Config comes from environment/data, not
   baked-in constants; unsupported combinations fail loudly.

## Workflow

- Plan first for anything non-trivial; verified vs to-verify separated.
- Implement → verify (`make verify` + browser check for GUI) → push.
  Parent verifies before anything is pushed. Small logical commits.
- Finish the current milestone before starting anything new; report
  progress while long work runs — silence reads as stuck.
- Completed work gets a step-by-step replication guide in simple
  language so the owner can redo it without help.
- Proto changes regenerate stubs (`make proto`) and update
  `docs/api/reference.md` in the same change. README status/milestone
  claims must match what actually works.

## Deterministic hooks

Rules that must never break are enforced by `scripts/hooks/check.py`
(stdlib only, no network), not left to prose:

- `--staged` — blocks staged credential material (private keys, tokens,
  hardcoded password/secret assignments) and forbidden files
  (`.env`, `*.pass`, `*.pem`, `*.key`).
- `--docker-copy` — every Dockerfile COPY source must exist, and every
  `include_str!`/`include_bytes!` file must be in the COPY set of
  Dockerfiles copying its source tree.
- `--agents` — this file stays ≤200 lines; `CLAUDE.md` imports it.
- `--pretooluse` — Claude Code hook (`.claude/settings.json`): blocks
  commands that echo credentials or write `credential.helper` into
  `.git/config`; after edits it re-runs the COPY/AGENTS checks.

Install the git hook once per clone:
`git config core.hooksPath scripts/hooks`. Run manually any time:
`python3 scripts/hooks/check.py --all`.

## Gotchas

- Ports: dashboard :8080, API :8081 in Compose (nginx proxies `/api`,
  `/healthz`, `/readyz`, `/metrics` same-origin); Vite dev :5173
  proxies to the API's local listener. Check your path before
  debugging connectivity.
- `make down` keeps Postgres/Redis volumes; deleting volumes deletes
  accounts and state. Confirm exactly what may be deleted first.
- Readiness (`/readyz`) covers Postgres, Redis, and engine — a green
  `/healthz` alone does not mean the stack works.
- KVM is not required for the current milestone and may not exist on
  the host. Do not add a KVM dependency to current-milestone paths.

# Security model

CloudForge is designed for a single trusted host and a small number of local
users. This document states what is protected, how, and what remains a known
limitation. It is not a claim of production readiness.

## Assets

- User passwords and session tokens.
- The JWT signing secret.
- Postgres and Redis credentials.
- The engine's ability to change host networking.
- Audit history and user progress.

## Authentication

- Passwords are hashed with Argon2id (`m=65536`, `t=3`, `p=2`) and stored in
  PHC string format. Plaintext passwords are never logged or persisted.
- Login compares against a dummy hash when the email is unknown, so response
  timing does not trivially reveal account existence.
- Sessions are HS256 JWTs with `iss`, `sub`, `exp`, `iat`, `jti` and `roles`.
  The parser enforces the signing method, issuer and expiry with a 15-second
  clock-skew allowance.
- The bearer middleware reloads the user and checks `is_active` on every
  request, so disabling an account takes effect immediately even if its token
  has not expired.
- There are no refresh tokens, password resets or email verification in
  milestone 1. Tokens expire after `CF_JWT_TTL` (default 1 hour).

## Authorization

- Roles are stored in `roles`/`user_roles`; new registrations receive
  `student`.
- Administrative endpoints are not exposed in milestone 1. The bootstrap
  administrator exists for later instructor and admin surfaces.
- Authorization is enforced server-side. The dashboard hiding a control is
  convenience, not a security boundary.

## Bootstrap administrator

If both `CF_BOOTSTRAP_ADMIN_EMAIL` and `CF_BOOTSTRAP_ADMIN_PASSWORD` are set,
startup creates the account or grants it the `admin` role. The password must be
at least 12 characters. An existing account's password is never reset, and the
bootstrap step is idempotent.

## Transport and browser exposure

- The default deployment is HTTP on localhost. Put a TLS-terminating reverse
  proxy in front of nginx before exposing it to a network.
- nginx sends `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY` and a
  strict referrer policy.
- CORS is an explicit allowlist (`CF_CORS_ORIGINS`). In compose the browser uses
  same-origin requests, so CORS is mostly relevant to the Vite dev server.
- The dashboard keeps the access token in `localStorage` (Zustand persist).
  Any XSS on the origin can read it. Treat the frontend origin as trusted; a
  cookie/BFF session is the recommended hardening step.

## Rate limiting and abuse

- Registration and login use a Redis fixed-window counter per client IP and
  scope (`CF_RATE_LIMIT_PER_MIN`, default 20/minute).
- If Redis is unavailable, auth endpoints fail closed with `503` rather than
  running unlimited.
- JSON bodies are capped at 1 MiB and decoded strictly (unknown fields
  rejected).
- Network validation accepts at most 50 networks plus subnets per request.

## Containers and privileges

- The Go API image runs as an unprivileged `cloudforge` user.
- Postgres and Redis are internal-only; only the API and frontend publish ports.
- The engine runs as root inside its container because network-namespace
  operations need `CAP_NET_ADMIN`/`CAP_NET_RAW`. The compose file grants only
  those two capabilities, not `privileged: true`.
- The engine gRPC port is **not** published to the host by default. It has no
  authentication of its own; anyone who can reach it can request host network
  operations. Keep it on the private compose network, or add mTLS/token auth
  before exposing it.
- The engine reports `privileged` and `net_admin` so the UI can show when real
  network mutation is unavailable.

## Secrets

- Configuration comes from environment variables prefixed `CF_`.
- `.env` is gitignored. `.env.example` contains placeholders only.
- The compose file contains development defaults so it can be inspected
  without a `.env`. They are public knowledge and must be replaced before any
  non-local use.
- `CF_JWT_SECRET` must be at least 32 characters. Generate one with
  `openssl rand -hex 32`.
- Rotating the JWT secret invalidates all sessions.
- Do not log tokens, passwords, database URLs or Redis passwords. The API logs
  method, route, status, duration and request ID.

## Audit

Security-relevant actions append to `audit_logs` with actor, action, target,
IP and user agent where available. Registration, login and role changes are
recorded. Audit rows are application data; protect the database accordingly.

## Known limitations

- No CSRF protection is needed for bearer-header requests, but the
  `localStorage` token model is XSS-sensitive.
- No token revocation list; disabling a user is the supported revocation path.
- The engine RPC interface is unauthenticated on the internal network.
- No TLS between the API and Postgres/Redis by default.
- No secrets manager integration; environment variables are the only source.
- Milestone 1 has no multi-tenant isolation beyond per-user rows and quotas.

## Production checklist

1. Set strong `CF_JWT_SECRET`, `POSTGRES_PASSWORD` and `CF_REDIS_PASSWORD`.
2. Set `CF_ENV=production` and terminate TLS in front of nginx.
3. Restrict published ports to localhost or a trusted interface.
4. Do not publish the engine gRPC port.
5. Back up the Postgres volume and test restores.
6. Review `CF_CORS_ORIGINS` and remove development origins.
7. Run `make verify` and confirm the capability list matches the host.
8. Monitor `cloudforge_engine_up`, 5xx rates and auth `429` volume.

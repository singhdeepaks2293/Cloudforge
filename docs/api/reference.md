# API reference

Base URL: `http://localhost:8081` (compose) or `http://localhost:8080`
(local API). The frontend proxies the same paths on its own origin.

All bodies are JSON. Authenticated endpoints require
`Authorization: Bearer <token>`.

## Error envelope

Non-2xx responses use one shape:

```json
{
  "error": {
    "code": "INVALID_CREDENTIALS",
    "message": "Email or password is incorrect.",
    "request_id": "localhost.localdomain/r1SK4PEEAj-000001"
  }
}
```

`code` is stable and safe to branch on; `message` is user-facing. Every
response carries an `X-Request-Id` header, and errors repeat it in the body.

## Health and metrics

### `GET /healthz`

Always `200` while the process is serving.

```json
{ "status": "ok", "service": "cloudforge-api", "version": "dev", "checked_at": "2026-11-21T15:54:51Z" }
```

### `GET /readyz`

`200` when Postgres and Redis respond; `503` with `status: "not_ready"`
otherwise. The engine is reported but does not fail readiness (it can be
restarted without losing product state).

```json
{
  "status": "ready",
  "components": {
    "postgres": { "status": "ok", "latency_ms": 2 },
    "redis": { "status": "ok", "latency_ms": 1 },
    "engine": { "status": "ok", "latency_ms": 1 }
  },
  "checked_at": "2026-11-21T15:54:51Z"
}
```

A failed component includes an `error` string.

### `GET /metrics`

Prometheus text format. Series include
`cloudforge_http_requests_total`, `cloudforge_http_request_duration_seconds`
and `cloudforge_engine_up`.

### `GET /api/v1/system/info`

Public build identity:

```json
{
  "name": "CloudForge",
  "version": "dev",
  "environment": "development",
  "milestone": 1,
  "started_at": "2026-11-21T15:50:00Z",
  "uptime_seconds": 291
}
```

## Authentication

### `POST /api/v1/auth/register`

Rate limited per IP (default 20/minute).

```json
{ "email": "ada@example.com", "display_name": "Ada Lovelace", "password": "a-long-password" }
```

- `email`: valid address, unique.
- `display_name`: 2-80 characters.
- `password`: at least 12 characters.

`201 Created` returns a session:

```json
{
  "token": "<jwt>",
  "token_type": "Bearer",
  "expires_at": "2026-11-21T16:54:51Z",
  "user": {
    "id": "0f4b6f2e-...",
    "email": "ada@example.com",
    "display_name": "Ada Lovelace",
    "roles": ["student"],
    "created_at": "2026-11-21T15:54:51Z"
  }
}
```

Errors: `422 INVALID_EMAIL`, `422 INVALID_DISPLAY_NAME`, `422 WEAK_PASSWORD`,
`409 EMAIL_TAKEN`, `429 RATE_LIMITED`, `503 DATABASE_UNAVAILABLE`.

### `POST /api/v1/auth/login`

```json
{ "email": "ada@example.com", "password": "a-long-password" }
```

`200 OK` with the same session shape. Invalid email and invalid password both
return `401 INVALID_CREDENTIALS`; disabled accounts return
`403 ACCOUNT_DISABLED`. Rate limited.

### `GET /api/v1/auth/me`

Returns the `user` object above.

## Dashboard

### `GET /api/v1/dashboard`

Returns live state for the authenticated user:

```json
{
  "lab_sessions": { "READY": 1, "STOPPED": 2 },
  "active_labs": 1,
  "compute": { "vms_running": 0, "containers_running": 0 },
  "storage_gb": 0,
  "quota": {
    "tier": "beginner",
    "max_vcpus": 1,
    "max_memory_mb": 1024,
    "max_storage_gb": 5,
    "max_lab_minutes": 30,
    "max_concurrent_labs": 1
  },
  "courses": [],
  "recent_activity": [],
  "achievements": [],
  "recommended_lessons": [],
  "xp_total": 0
}
```

The UI treats this as authoritative and renders empty states rather than
inventing content.

## System

### `GET /api/v1/system/engine`

Returns engine availability, host facts and capabilities:

```json
{
  "available": true,
  "version": "0.1.0",
  "kernel_release": "6.16.10-100.fc43.x86_64",
  "privileged": false,
  "net_admin": false,
  "active_labs": 0,
  "managed_resources": 0,
  "capabilities": [
    { "name": "network.validation", "fidelity": "REAL", "supported": true, "limitations": null },
    { "name": "network.namespace.create", "fidelity": "UNSUPPORTED", "supported": false,
      "limitations": ["Requires CAP_NET_ADMIN and a later milestone"] }
  ],
  "checked_at": "2026-11-21T15:54:51Z"
}
```

When the engine is unreachable, `available` is `false` and `error` explains why.

### `GET /api/v1/system/providers`

```json
{
  "providers": [
    {
      "service": "ec2",
      "operation": "RunInstances",
      "implementation": "kvm",
      "fidelity": "UNSUPPORTED",
      "supported": false,
      "limitations": ["KVM is unavailable on this host"],
      "configuration_requirements": ["/dev/kvm", "libvirt"],
      "health": "unavailable",
      "updated_at": "2026-11-21T15:50:00Z"
    }
  ]
}
```

## Network validation

### `POST /api/v1/network/validate`

At most 50 networks and subnets per request. Names are unique; subnets must
reference a network name and be contained by it.

```json
{
  "lab_id": "optional-lab-id",
  "networks": [{ "name": "vpc", "cidr": "10.0.0.0/16" }],
  "subnets": [{ "name": "public-a", "network_name": "vpc", "cidr": "10.0.1.0/24" }]
}
```

`200 OK`:

```json
{
  "valid": false,
  "issues": [
    { "severity": "ERROR", "code": "SUBNET_OUTSIDE_NETWORK",
      "message": "subnet 10.1.0.0/24 is not inside network 10.0.0.0/16", "resource": "public-a" }
  ],
  "request_id": "..."
}
```

Issues use severities `INFO`, `WARNING` and `ERROR`; `valid` is false when any
`ERROR` is present. Errors: `422 EMPTY_TOPOLOGY`,
`422 TOPOLOGY_TOO_LARGE`, `503 ENGINE_UNAVAILABLE`.

## Rate limiting

Registration and login share a fixed window per client IP and scope. When the
limit is exceeded the API returns `429 RATE_LIMITED` with a `Retry-After`
header in seconds. If Redis is unavailable, auth endpoints fail closed with
`503 RATE_LIMITER_UNAVAILABLE`.

## Common status codes

| Code | Meaning |
| --- | --- |
| 400 | Malformed JSON or bad query |
| 401 | Missing/invalid/expired token, bad credentials |
| 403 | Disabled account |
| 409 | Email already registered |
| 422 | Semantically invalid input |
| 429 | Rate limited |
| 503 | Postgres, Redis or engine unavailable |

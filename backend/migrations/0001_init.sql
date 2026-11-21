-- CloudForge core schema.
-- Every resource is owned by a user and, where applicable, a lab session.
-- Labels and provider identifiers are never used for authorization.

CREATE TABLE roles (
    id          smallserial PRIMARY KEY,
    name        text NOT NULL UNIQUE,
    description text NOT NULL DEFAULT ''
);

CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text NOT NULL,
    password_hash text NOT NULL,
    display_name  text NOT NULL,
    status        text NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active', 'suspended', 'deleted')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_lower_idx ON users (lower(email));

CREATE TABLE user_roles (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id smallint NOT NULL REFERENCES roles (id) ON DELETE RESTRICT,
    granted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role_id)
);

CREATE TABLE courses (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug              text NOT NULL UNIQUE,
    title             text NOT NULL,
    description       text NOT NULL DEFAULT '',
    difficulty        text NOT NULL DEFAULT 'beginner'
                      CHECK (difficulty IN ('beginner', 'intermediate', 'advanced')),
    estimated_minutes integer NOT NULL DEFAULT 0 CHECK (estimated_minutes >= 0),
    published         boolean NOT NULL DEFAULT false,
    created_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE course_modules (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    course_id   uuid NOT NULL REFERENCES courses (id) ON DELETE CASCADE,
    position    integer NOT NULL CHECK (position >= 0),
    title       text NOT NULL,
    description text NOT NULL DEFAULT '',
    UNIQUE (course_id, position)
);

CREATE TABLE lessons (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    module_id         uuid NOT NULL REFERENCES course_modules (id) ON DELETE CASCADE,
    slug              text NOT NULL,
    title             text NOT NULL,
    content_md        text NOT NULL DEFAULT '',
    estimated_minutes integer NOT NULL DEFAULT 0 CHECK (estimated_minutes >= 0),
    position          integer NOT NULL CHECK (position >= 0),
    published         boolean NOT NULL DEFAULT false,
    UNIQUE (module_id, position),
    UNIQUE (module_id, slug)
);

CREATE TABLE lab_definitions (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug              text NOT NULL UNIQUE,
    title             text NOT NULL,
    description       text NOT NULL DEFAULT '',
    difficulty        text NOT NULL DEFAULT 'beginner'
                      CHECK (difficulty IN ('beginner', 'intermediate', 'advanced')),
    provider          text NOT NULL DEFAULT 'docker',
    definition        jsonb NOT NULL DEFAULT '{}'::jsonb,
    estimated_minutes integer NOT NULL DEFAULT 30 CHECK (estimated_minutes > 0),
    created_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE host_agents (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name              text NOT NULL UNIQUE,
    endpoint          text NOT NULL,
    state             text NOT NULL DEFAULT 'unknown'
                      CHECK (state IN ('unknown', 'online', 'offline', 'draining')),
    capabilities      jsonb NOT NULL DEFAULT '{}'::jsonb,
    last_heartbeat_at timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE host_resources (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    host_agent_id uuid NOT NULL REFERENCES host_agents (id) ON DELETE CASCADE,
    resource_type text NOT NULL,
    capacity      numeric NOT NULL DEFAULT 0,
    allocated     numeric NOT NULL DEFAULT 0,
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE lab_sessions (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lab_definition_id uuid NOT NULL REFERENCES lab_definitions (id) ON DELETE RESTRICT,
    user_id           uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    host_agent_id     uuid REFERENCES host_agents (id) ON DELETE SET NULL,
    state             text NOT NULL DEFAULT 'CREATED'
                      CHECK (state IN ('CREATED', 'PROVISIONING', 'READY', 'RUNNING',
                                       'VALIDATING', 'COMPLETED', 'STOPPING', 'STOPPED',
                                       'FAILED', 'EXPIRED', 'DESTROYING', 'DESTROYED')),
    failure_reason    text,
    started_at        timestamptz,
    expires_at        timestamptz,
    ended_at          timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX lab_sessions_user_state_idx ON lab_sessions (user_id, state);
CREATE INDEX lab_sessions_expiry_idx ON lab_sessions (expires_at)
    WHERE state IN ('READY', 'RUNNING', 'VALIDATING');

CREATE TABLE lab_resources (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lab_session_id       uuid NOT NULL REFERENCES lab_sessions (id) ON DELETE CASCADE,
    owner_id             uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider             text NOT NULL,
    resource_type        text NOT NULL,
    provider_resource_id text NOT NULL,
    state                text NOT NULL DEFAULT 'creating',
    configuration        jsonb NOT NULL DEFAULT '{}'::jsonb,
    cleanup_status       text NOT NULL DEFAULT 'pending'
                         CHECK (cleanup_status IN ('pending', 'cleaning', 'cleaned', 'failed')),
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX lab_resources_session_idx ON lab_resources (lab_session_id);
CREATE INDEX lab_resources_owner_idx ON lab_resources (owner_id);
CREATE UNIQUE INDEX lab_resources_provider_id_idx
    ON lab_resources (provider, resource_type, provider_resource_id);

CREATE TABLE resource_relationships (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    from_resource uuid NOT NULL REFERENCES lab_resources (id) ON DELETE CASCADE,
    to_resource   uuid NOT NULL REFERENCES lab_resources (id) ON DELETE CASCADE,
    relation      text NOT NULL,
    UNIQUE (from_resource, to_resource, relation)
);

CREATE TABLE lab_events (
    id            bigserial PRIMARY KEY,
    lab_session_id uuid REFERENCES lab_sessions (id) ON DELETE CASCADE,
    user_id       uuid REFERENCES users (id) ON DELETE SET NULL,
    event_type    text NOT NULL,
    severity      text NOT NULL DEFAULT 'info'
                  CHECK (severity IN ('debug', 'info', 'warning', 'error')),
    message       text NOT NULL,
    payload       jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX lab_events_session_idx ON lab_events (lab_session_id, created_at DESC);
CREATE INDEX lab_events_user_idx ON lab_events (user_id, created_at DESC);

CREATE TABLE lab_validations (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lab_session_id uuid NOT NULL REFERENCES lab_sessions (id) ON DELETE CASCADE,
    validator      text NOT NULL,
    passed         boolean NOT NULL,
    details        jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE lab_submissions (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lab_session_id uuid NOT NULL REFERENCES lab_sessions (id) ON DELETE CASCADE,
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    submission     jsonb NOT NULL DEFAULT '{}'::jsonb,
    passed         boolean NOT NULL DEFAULT false,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE emulator_instances (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider   text NOT NULL,
    service    text NOT NULL,
    endpoint   text NOT NULL,
    state      text NOT NULL DEFAULT 'unknown',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE course_enrollments (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    course_id    uuid NOT NULL REFERENCES courses (id) ON DELETE CASCADE,
    enrolled_at  timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    UNIQUE (user_id, course_id)
);

CREATE TABLE user_progress (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    lesson_id    uuid NOT NULL REFERENCES lessons (id) ON DELETE CASCADE,
    status       text NOT NULL DEFAULT 'not_started'
                 CHECK (status IN ('not_started', 'in_progress', 'completed')),
    score        integer CHECK (score IS NULL OR (score >= 0 AND score <= 100)),
    completed_at timestamptz,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, lesson_id)
);

CREATE TABLE achievements (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code        text NOT NULL UNIQUE,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    xp          integer NOT NULL DEFAULT 0 CHECK (xp >= 0)
);

CREATE TABLE user_achievements (
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    achievement_id uuid NOT NULL REFERENCES achievements (id) ON DELETE CASCADE,
    awarded_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, achievement_id)
);

CREATE TABLE xp_transactions (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    amount      integer NOT NULL,
    reason      text NOT NULL,
    source_type text NOT NULL DEFAULT '',
    source_id   text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX xp_transactions_user_idx ON xp_transactions (user_id, created_at DESC);

CREATE TABLE audit_logs (
    id          bigserial PRIMARY KEY,
    actor_id    uuid REFERENCES users (id) ON DELETE SET NULL,
    action      text NOT NULL,
    target_type text NOT NULL DEFAULT '',
    target_id   text NOT NULL DEFAULT '',
    request_id  text NOT NULL DEFAULT '',
    ip          inet,
    metadata    jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_actor_idx ON audit_logs (actor_id, created_at DESC);

CREATE TABLE instructor_assignments (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    instructor_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    course_id     uuid NOT NULL REFERENCES courses (id) ON DELETE CASCADE,
    assigned_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (instructor_id, course_id)
);

CREATE TABLE terraform_runs (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lab_session_id uuid NOT NULL REFERENCES lab_sessions (id) ON DELETE CASCADE,
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    state          text NOT NULL DEFAULT 'pending'
                   CHECK (state IN ('pending', 'planning', 'planned', 'applying',
                                    'applied', 'destroying', 'destroyed', 'failed')),
    plan_output    text NOT NULL DEFAULT '',
    apply_output   text NOT NULL DEFAULT '',
    started_at     timestamptz,
    finished_at    timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE terminal_sessions (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lab_session_id uuid NOT NULL REFERENCES lab_sessions (id) ON DELETE CASCADE,
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    state          text NOT NULL DEFAULT 'open'
                   CHECK (state IN ('open', 'closed', 'expired')),
    expires_at     timestamptz NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE network_topologies (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lab_session_id uuid NOT NULL REFERENCES lab_sessions (id) ON DELETE CASCADE,
    name           text NOT NULL,
    spec           jsonb NOT NULL DEFAULT '{}'::jsonb,
    state          text NOT NULL DEFAULT 'declared',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE network_allocations (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    topology_id         uuid NOT NULL REFERENCES network_topologies (id) ON DELETE CASCADE,
    subnet              text NOT NULL,
    cidr                cidr NOT NULL,
    allocated_addresses integer NOT NULL DEFAULT 0 CHECK (allocated_addresses >= 0),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (topology_id, subnet)
);

CREATE TABLE provider_capabilities (
    id                          bigserial PRIMARY KEY,
    service                     text NOT NULL,
    operation                   text NOT NULL,
    implementation              text NOT NULL,
    fidelity                    text NOT NULL
                                CHECK (fidelity IN ('REAL', 'API_EMULATED', 'SIMULATED',
                                                    'PARTIAL', 'UNSUPPORTED')),
    supported                   boolean NOT NULL,
    limitations                 text[] NOT NULL DEFAULT '{}',
    configuration_requirements  text[] NOT NULL DEFAULT '{}',
    health                      text NOT NULL DEFAULT 'unknown'
                                CHECK (health IN ('unknown', 'healthy', 'degraded', 'unhealthy')),
    updated_at                  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (service, operation, implementation)
);

CREATE TABLE resource_quotas (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    scope               text NOT NULL CHECK (scope IN ('global', 'role', 'user')),
    scope_id            text NOT NULL,
    tier                text NOT NULL,
    max_vcpus           integer NOT NULL CHECK (max_vcpus > 0),
    max_memory_mb       integer NOT NULL CHECK (max_memory_mb > 0),
    max_storage_gb      integer NOT NULL CHECK (max_storage_gb > 0),
    max_lab_minutes     integer NOT NULL CHECK (max_lab_minutes > 0),
    max_concurrent_labs integer NOT NULL CHECK (max_concurrent_labs > 0),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (scope, scope_id, tier)
);

CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER users_set_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER lab_sessions_set_updated_at
    BEFORE UPDATE ON lab_sessions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER lab_resources_set_updated_at
    BEFORE UPDATE ON lab_resources
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER network_topologies_set_updated_at
    BEFORE UPDATE ON network_topologies
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

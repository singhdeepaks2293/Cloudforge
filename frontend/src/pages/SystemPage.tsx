import { useQuery } from '@tanstack/react-query'
import { AlertTriangle, RefreshCw, ShieldAlert } from 'lucide-react'

import { ErrorState, LoadingState } from '../components/AsyncState'
import { PageHeader } from '../components/PageHeader'
import { StatusBadge, type Tone } from '../components/StatusBadge'
import { ApiError, api } from '../lib/api'
import { useAuth } from '../lib/auth'
import { fidelityTone, formatRelative, titleCase } from '../lib/format'
import type { EngineCapability, EngineInfo, ProviderCapability } from '../lib/types'

function describeError(error: unknown): string {
  return error instanceof ApiError ? error.message : 'The system status could not be loaded.'
}

function healthTone(status: string): Tone {
  switch (status.toLowerCase()) {
    case 'ok':
    case 'healthy':
    case 'ready':
      return 'ok'
    case 'degraded':
      return 'warn'
    default:
      return 'bad'
  }
}

export function SystemPage() {
  const token = useAuth((state) => state.token) as string

  const engine = useQuery({
    queryKey: ['system-engine'],
    queryFn: () => api.engine(token),
    enabled: Boolean(token),
  })
  const providers = useQuery({
    queryKey: ['system-providers'],
    queryFn: () => api.providers(token),
    enabled: Boolean(token),
  })
  const ready = useQuery({
    queryKey: ['readyz'],
    queryFn: () => api.readyz(),
    refetchInterval: 30_000,
  })

  const busy = engine.isFetching || providers.isFetching || ready.isFetching

  function refresh() {
    void engine.refetch()
    void providers.refetch()
    void ready.refetch()
  }

  const capabilities: EngineCapability[] = engine.data?.capabilities ?? []
  const providerRows: ProviderCapability[] = providers.data?.providers ?? []

  return (
    <div className="space-y-6">
      <PageHeader
        title="System status"
        subtitle="What the control plane, engine and providers actually report right now."
        actions={
          <button type="button" className="btn-ghost" onClick={refresh} disabled={busy}>
            <RefreshCw className={`size-4 ${busy ? 'animate-spin' : ''}`} aria-hidden="true" />
            Refresh
          </button>
        }
      />

      <div className="grid gap-6 lg:grid-cols-3">
        <section className="card lg:col-span-2" aria-labelledby="engine-heading">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h2 id="engine-heading" className="card-title">
              Infrastructure engine
            </h2>
            {engine.data && (
              <StatusBadge
                label={engine.data.available ? 'Available' : 'Unavailable'}
                tone={engine.data.available ? 'ok' : 'bad'}
              />
            )}
          </div>

          {engine.isPending ? (
            <LoadingState label="Checking the Rust engine…" />
          ) : engine.isError ? (
            <div className="mt-4">
              <ErrorState message={describeError(engine.error)} onRetry={() => void engine.refetch()} />
            </div>
          ) : engine.data ? (
            engine.data.available ? (
              <EngineDetails engine={engine.data} />
            ) : (
              <div className="mt-4 rounded-xl border border-bad/30 bg-bad/5 p-4">
                <div className="flex items-start gap-3">
                  <AlertTriangle className="mt-0.5 size-5 shrink-0 text-bad" aria-hidden="true" />
                  <div>
                    <p className="text-sm font-semibold text-bad">Engine is not reachable</p>
                    <p className="mt-1 text-sm text-slate-300">
                      {engine.data.error || 'The gRPC health check did not respond.'}
                    </p>
                    <p className="mt-2 text-xs text-muted">
                      Start the Rust engine (
                      <span className="font-mono">cargo run -p cloudforge-grpc-server</span>) or the
                      compose stack, then refresh.
                    </p>
                  </div>
                </div>
              </div>
            )
          ) : null}
        </section>

        <section className="card" aria-labelledby="readiness-heading">
          <div className="flex items-center justify-between gap-3">
            <h2 id="readiness-heading" className="card-title">
              Readiness
            </h2>
            {ready.data && <StatusBadge label={titleCase(ready.data.status)} tone={healthTone(ready.data.status)} />}
          </div>
          {ready.isPending ? (
            <LoadingState label="Probing dependencies…" />
          ) : ready.isError ? (
            <p className="mt-4 text-sm text-bad">{describeError(ready.error)}</p>
          ) : ready.data ? (
            <>
              <ul className="mt-4 space-y-3">
                {Object.entries(ready.data.components).map(([name, component]) => (
                  <li key={name} className="flex items-start justify-between gap-3">
                    <div>
                      <p className="text-sm font-medium text-slate-200">{titleCase(name)}</p>
                      <p className="text-xs text-muted">
                        {component.latency_ms} ms
                        {component.error ? ` · ${component.error}` : ''}
                      </p>
                    </div>
                    <StatusBadge label={titleCase(component.status)} tone={healthTone(component.status)} />
                  </li>
                ))}
              </ul>
              <p className="mt-4 text-xs text-muted">
                Checked {formatRelative(ready.data.checked_at)}. Rechecks every 30 seconds.
              </p>
            </>
          ) : null}
        </section>
      </div>

      <section className="card" aria-labelledby="capabilities-heading">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 id="capabilities-heading" className="card-title">
            Engine capabilities
          </h2>
          <span className="text-xs text-muted">{capabilities.length} declared</span>
        </div>
        {capabilities.length === 0 ? (
          <p className="mt-4 text-sm text-muted">The engine reported no capabilities.</p>
        ) : (
          <div className="mt-4 overflow-x-auto">
            <table className="table-base">
              <thead>
                <tr>
                  <th scope="col">Capability</th>
                  <th scope="col">Fidelity</th>
                  <th scope="col">Status</th>
                  <th scope="col">Limitations</th>
                </tr>
              </thead>
              <tbody>
                {capabilities.map((capability) => (
                  <tr key={capability.name}>
                    <td className="font-mono text-xs text-slate-200">{capability.name}</td>
                    <td>
                      <StatusBadge label={titleCase(capability.fidelity)} tone={fidelityTone(capability.fidelity)} />
                    </td>
                    <td>
                      <StatusBadge
                        label={capability.supported ? 'Supported' : 'Not supported'}
                        tone={capability.supported ? 'ok' : 'bad'}
                        dot={false}
                      />
                    </td>
                    <td className="text-xs text-muted">
                      {capability.limitations && capability.limitations.length > 0
                        ? capability.limitations.join('; ')
                        : '—'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <dl className="mt-4 grid gap-2 border-t border-edge pt-4 text-xs text-muted sm:grid-cols-2">
          <div>
            <dt className="inline font-semibold text-ok">Real</dt>{' '}
            <dd className="inline">executes the actual operation on this host.</dd>
          </div>
          <div>
            <dt className="inline font-semibold text-bad">Unsupported</dt>{' '}
            <dd className="inline">declared for honesty but not implemented; calls fail closed.</dd>
          </div>
        </dl>
      </section>

      <section className="card" aria-labelledby="providers-heading">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 id="providers-heading" className="card-title">
            Provider capabilities
          </h2>
          <span className="text-xs text-muted">{providerRows.length} rows</span>
        </div>
        {providers.isPending ? (
          <LoadingState label="Loading providers…" />
        ) : providers.isError ? (
          <p className="mt-4 text-sm text-bad">{describeError(providers.error)}</p>
        ) : providerRows.length === 0 ? (
          <p className="mt-4 text-sm text-muted">No provider capabilities are registered.</p>
        ) : (
          <div className="mt-4 overflow-x-auto">
            <table className="table-base">
              <thead>
                <tr>
                  <th scope="col">Service</th>
                  <th scope="col">Operation</th>
                  <th scope="col">Implementation</th>
                  <th scope="col">Fidelity</th>
                  <th scope="col">Health</th>
                  <th scope="col">Limitations</th>
                </tr>
              </thead>
              <tbody>
                {providerRows.map((row) => (
                  <tr key={`${row.service}/${row.operation}`}>
                    <td className="text-slate-200">{row.service}</td>
                    <td className="font-mono text-xs text-slate-300">{row.operation}</td>
                    <td className="text-xs text-muted">{titleCase(row.implementation)}</td>
                    <td>
                      <StatusBadge label={titleCase(row.fidelity)} tone={fidelityTone(row.fidelity)} />
                    </td>
                    <td>
                      <StatusBadge label={titleCase(row.health)} tone={healthTone(row.health)} />
                    </td>
                    <td className="text-xs text-muted">
                      {row.limitations && row.limitations.length > 0 ? row.limitations.join('; ') : '—'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <p className="flex items-start gap-2 text-xs text-muted">
        <ShieldAlert className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
        CloudForge never reports simulated provisioning as real. KVM-backed labs require a host with
        hardware virtualisation and the engine running with network privileges.
      </p>
    </div>
  )
}

function EngineDetails({ engine }: { engine: EngineInfo }) {
  return (
    <div className="mt-4 space-y-4">
      <dl className="grid grid-cols-2 gap-4 text-sm sm:grid-cols-3">
        <div>
          <dt className="text-xs text-muted">Version</dt>
          <dd className="font-mono text-slate-200">{engine.version || 'unknown'}</dd>
        </div>
        <div>
          <dt className="text-xs text-muted">Kernel</dt>
          <dd className="font-mono text-slate-200">{engine.kernel_release || 'unknown'}</dd>
        </div>
        <div>
          <dt className="text-xs text-muted">Active labs</dt>
          <dd className="font-mono text-slate-200">{engine.active_labs}</dd>
        </div>
        <div>
          <dt className="text-xs text-muted">Managed resources</dt>
          <dd className="font-mono text-slate-200">{engine.managed_resources}</dd>
        </div>
        <div>
          <dt className="text-xs text-muted">Privileged</dt>
          <dd className="font-mono text-slate-200">{engine.privileged ? 'yes' : 'no'}</dd>
        </div>
        <div>
          <dt className="text-xs text-muted">NET_ADMIN</dt>
          <dd className="font-mono text-slate-200">{engine.net_admin ? 'yes' : 'no'}</dd>
        </div>
      </dl>

      {!engine.net_admin && (
        <div className="flex items-start gap-3 rounded-xl border border-warn/30 bg-warn/5 p-3">
          <AlertTriangle className="mt-0.5 size-4 shrink-0 text-warn" aria-hidden="true" />
          <p className="text-xs text-slate-300">
            The engine lacks <span className="font-mono">CAP_NET_ADMIN</span>. Validation and inspection
            still work; real network mutations stay disabled until the engine runs with network privileges.
          </p>
        </div>
      )}

      <p className="text-xs text-muted">Checked {formatRelative(engine.checked_at)}.</p>
    </div>
  )
}

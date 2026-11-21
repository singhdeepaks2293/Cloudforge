import { useQuery } from '@tanstack/react-query'
import {
  Activity,
  BookOpen,
  Boxes,
  Cpu,
  FlaskConical,
  HardDrive,
  RefreshCw,
  Trophy,
  Zap,
} from 'lucide-react'

import { ErrorState, LoadingState } from '../components/AsyncState'
import { Meter } from '../components/Meter'
import { PageHeader } from '../components/PageHeader'
import { StatCard } from '../components/StatCard'
import { StatusBadge, type Tone } from '../components/StatusBadge'
import { ApiError, api } from '../lib/api'
import { useAuth } from '../lib/auth'
import { formatMegabytes, formatRelative, severityTone, titleCase } from '../lib/format'
import type { Activity as ActivityItem } from '../lib/types'

const sessionTone: Record<string, Tone> = {
  READY: 'ok',
  RUNNING: 'ok',
  PROVISIONING: 'warn',
  VALIDATING: 'warn',
  STOPPED: 'neutral',
  COMPLETED: 'neutral',
  FAILED: 'bad',
  EXPIRED: 'bad',
  DELETED: 'neutral',
}

function describeError(error: unknown): string {
  return error instanceof ApiError ? error.message : 'The dashboard could not be loaded.'
}

export function DashboardPage() {
  const token = useAuth((state) => state.token)
  const user = useAuth((state) => state.user)

  const { data, isPending, isError, error, refetch, isFetching } = useQuery({
    queryKey: ['dashboard', user?.id],
    queryFn: ({ signal }) => api.dashboard(token as string, signal),
    enabled: Boolean(token),
  })

  if (isPending) {
    return <LoadingState label="Loading your lab state…" />
  }
  if (isError || !data) {
    return <ErrorState message={describeError(error)} onRetry={() => void refetch()} />
  }

  const firstName = (user?.display_name ?? 'engineer').split(' ')[0]

  return (
    <div className="space-y-6">
      <PageHeader
        title={`Welcome back, ${firstName}`}
        subtitle="Live state from the control plane. Nothing here is sample data."
        actions={
          <button type="button" className="btn-ghost" onClick={() => void refetch()} disabled={isFetching}>
            <RefreshCw className={`size-4 ${isFetching ? 'animate-spin' : ''}`} aria-hidden="true" />
            Refresh
          </button>
        }
      />

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-5">
        <StatCard label="Active labs" value={data.active_labs} icon={<FlaskConical className="size-5" />} />
        <StatCard label="Experience" value={`${data.xp_total} XP`} icon={<Zap className="size-5" />} />
        <StatCard label="Running VMs" value={data.compute.vms_running} icon={<Cpu className="size-5" />} />
        <StatCard
          label="Containers"
          value={data.compute.containers_running}
          icon={<Boxes className="size-5" />}
        />
        <StatCard
          label="Storage"
          value={`${Number.isInteger(data.storage_gb) ? data.storage_gb : data.storage_gb.toFixed(1)} GB`}
          icon={<HardDrive className="size-5" />}
        />
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        <section className="card lg:col-span-2" aria-labelledby="sessions-heading">
          <div className="flex items-center justify-between gap-3">
            <h2 id="sessions-heading" className="card-title">
              Lab sessions
            </h2>
            <span className="text-xs text-muted">{data.active_labs} active</span>
          </div>
          {Object.keys(data.lab_sessions).length === 0 ? (
            <p className="mt-4 text-sm text-muted">
              No lab sessions yet. Guided labs arrive with the curriculum milestone.
            </p>
          ) : (
            <div className="mt-4 flex flex-wrap gap-2">
              {Object.entries(data.lab_sessions)
                .sort(([left], [right]) => left.localeCompare(right))
                .map(([state, count]) => (
                  <StatusBadge key={state} tone={sessionTone[state] ?? 'neutral'} label={`${titleCase(state)}: ${count}`} />
                ))}
            </div>
          )}
        </section>

        <section className="card" aria-labelledby="quota-heading">
          <div className="flex items-center justify-between gap-3">
            <h2 id="quota-heading" className="card-title">
              Quota
            </h2>
            <StatusBadge label={titleCase(data.quota.tier)} tone="neutral" dot={false} />
          </div>
          <div className="mt-4 space-y-4">
            <Meter
              label="Concurrent labs"
              value={data.active_labs}
              max={data.quota.max_concurrent_labs}
            />
            <Meter label="Storage (GB)" value={Math.round(data.storage_gb)} max={data.quota.max_storage_gb} />
            <dl className="grid grid-cols-2 gap-3 text-sm">
              <div>
                <dt className="text-xs text-muted">vCPUs</dt>
                <dd className="font-mono text-slate-200">{data.quota.max_vcpus}</dd>
              </div>
              <div>
                <dt className="text-xs text-muted">Memory</dt>
                <dd className="font-mono text-slate-200">{formatMegabytes(data.quota.max_memory_mb)}</dd>
              </div>
              <div>
                <dt className="text-xs text-muted">Lab minutes</dt>
                <dd className="font-mono text-slate-200">{data.quota.max_lab_minutes}</dd>
              </div>
              <div>
                <dt className="text-xs text-muted">Concurrent</dt>
                <dd className="font-mono text-slate-200">{data.quota.max_concurrent_labs}</dd>
              </div>
            </dl>
          </div>
        </section>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <section className="card" aria-labelledby="courses-heading">
          <h2 id="courses-heading" className="card-title">
            Courses
          </h2>
          {data.courses.length === 0 ? (
            <p className="mt-4 text-sm text-muted">You are not enrolled in a course yet.</p>
          ) : (
            <ul className="mt-4 space-y-4">
              {data.courses.map((course) => (
                <li key={course.id}>
                  <div className="flex items-center justify-between gap-3 text-sm">
                    <span className="font-medium text-slate-100">{course.title}</span>
                    <span className="font-mono text-xs text-muted">{course.percent}%</span>
                  </div>
                  <div className="mt-2">
                    <Meter value={course.completed_lessons} max={course.total_lessons} />
                  </div>
                </li>
              ))}
            </ul>
          )}
        </section>

        <section className="card" aria-labelledby="recommended-heading">
          <h2 id="recommended-heading" className="card-title">
            Recommended lessons
          </h2>
          {data.recommended_lessons.length === 0 ? (
            <p className="mt-4 text-sm text-muted">
              No lessons available yet. Published lessons appear here.
            </p>
          ) : (
            <ul className="mt-4 space-y-3">
              {data.recommended_lessons.map((lesson) => (
                <li key={lesson.id} className="flex items-start gap-3 rounded-lg border border-edge/60 p-3">
                  <BookOpen className="mt-0.5 size-4 shrink-0 text-accent" aria-hidden="true" />
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium text-slate-100">{lesson.title}</p>
                    <p className="truncate text-xs text-muted">
                      {lesson.course_title} · {lesson.module_title} · {lesson.estimated_minutes} min
                    </p>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <section className="card" aria-labelledby="activity-heading">
          <h2 id="activity-heading" className="card-title">
            Recent activity
          </h2>
          {data.recent_activity.length === 0 ? (
            <p className="mt-4 text-sm text-muted">No events recorded yet.</p>
          ) : (
            <ul className="mt-4 space-y-3">
              {data.recent_activity.map((item) => (
                <ActivityRow key={item.id} item={item} />
              ))}
            </ul>
          )}
        </section>

        <section className="card" aria-labelledby="achievements-heading">
          <h2 id="achievements-heading" className="card-title">
            Achievements
          </h2>
          {data.achievements.length === 0 ? (
            <p className="mt-4 text-sm text-muted">No achievements awarded yet.</p>
          ) : (
            <ul className="mt-4 space-y-3">
              {data.achievements.map((achievement) => (
                <li key={achievement.code} className="flex items-start gap-3 rounded-lg border border-edge/60 p-3">
                  <Trophy className="mt-0.5 size-4 shrink-0 text-warn" aria-hidden="true" />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center justify-between gap-2">
                      <p className="text-sm font-medium text-slate-100">{achievement.name}</p>
                      <span className="font-mono text-xs text-warn">+{achievement.xp} XP</span>
                    </div>
                    <p className="text-xs text-muted">{achievement.description}</p>
                    <p className="mt-1 text-xs text-muted">{formatRelative(achievement.awarded_at)}</p>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </div>
  )
}

function ActivityRow({ item }: { item: ActivityItem }) {
  const tone = severityTone(item.severity)
  const dot = { ok: 'bg-ok', warn: 'bg-warn', bad: 'bg-bad', neutral: 'bg-slate-400' }[tone]
  return (
    <li className="flex items-start gap-3">
      <span className={`mt-1.5 size-2 shrink-0 rounded-full ${dot}`} aria-hidden="true" />
      <div className="min-w-0 flex-1">
        <p className="text-sm text-slate-200">{item.message}</p>
        <p className="text-xs text-muted">
          {titleCase(item.event_type)} · {formatRelative(item.created_at)}
        </p>
      </div>
      <Activity className="mt-0.5 size-4 shrink-0 text-muted" aria-hidden="true" />
    </li>
  )
}

export interface User {
  id: string
  email: string
  display_name: string
  roles: string[]
  created_at: string
}

export interface SessionResponse {
  token: string
  token_type: string
  expires_at: string
  user: User
}

export interface ComputeSummary {
  vms_running: number
  containers_running: number
}

export interface QuotaSummary {
  tier: string
  max_vcpus: number
  max_memory_mb: number
  max_storage_gb: number
  max_lab_minutes: number
  max_concurrent_labs: number
}

export interface CourseProgress {
  id: string
  title: string
  total_lessons: number
  completed_lessons: number
  percent: number
}

export interface Activity {
  id: number
  event_type: string
  severity: string
  message: string
  created_at: string
}

export interface Achievement {
  code: string
  name: string
  description: string
  xp: number
  awarded_at: string
}

export interface LessonSummary {
  id: string
  title: string
  course_title: string
  module_title: string
  estimated_minutes: number
}

export interface Dashboard {
  lab_sessions: Record<string, number>
  active_labs: number
  compute: ComputeSummary
  storage_gb: number
  quota: QuotaSummary
  courses: CourseProgress[]
  recent_activity: Activity[]
  achievements: Achievement[]
  recommended_lessons: LessonSummary[]
  xp_total: number
}

export interface EngineCapability {
  name: string
  fidelity: string
  supported: boolean
  limitations: string[] | null
}

export interface EngineInfo {
  available: boolean
  version?: string
  build_commit?: string
  kernel_release?: string
  privileged: boolean
  net_admin: boolean
  active_labs: number
  managed_resources: number
  capabilities: EngineCapability[]
  checked_at: string
  error?: string
}

export interface ProviderCapability {
  service: string
  operation: string
  implementation: string
  fidelity: string
  supported: boolean
  limitations: string[] | null
  configuration_requirements: string[] | null
  health: string
  updated_at: string
}

export interface ValidationIssue {
  severity: string
  code: string
  message: string
  resource: string
}

export interface ValidationResult {
  valid: boolean
  issues: ValidationIssue[]
  request_id?: string
}

export interface ComponentHealth {
  status: string
  latency_ms: number
  error?: string
}

export interface Readyz {
  status: string
  components: Record<string, ComponentHealth>
  checked_at: string
}

export interface SystemInfo {
  name: string
  version: string
  environment: string
  milestone: number
  started_at: string
  uptime_seconds: number
}

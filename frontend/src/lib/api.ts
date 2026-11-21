import type {
  Dashboard,
  EngineInfo,
  ProviderCapability,
  Readyz,
  SessionResponse,
  SystemInfo,
  User,
  ValidationIssue,
  ValidationResult,
} from './types'

const API_BASE = (import.meta.env.VITE_API_BASE_URL ?? '').replace(/\/$/, '')

export class ApiError extends Error {
  readonly code: string
  readonly status: number
  readonly requestId?: string

  constructor(code: string, message: string, status: number, requestId?: string) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
    this.requestId = requestId
  }
}

interface RequestOptions {
  method?: 'GET' | 'POST'
  body?: unknown
  token?: string | null
  signal?: AbortSignal
}

interface ErrorEnvelope {
  error?: {
    code?: string
    message?: string
    request_id?: string
  }
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json'
  }
  if (options.token) {
    headers.Authorization = `Bearer ${options.token}`
  }

  let response: Response
  try {
    response = await fetch(`${API_BASE}${path}`, {
      method: options.method ?? 'GET',
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      signal: options.signal,
    })
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      throw error
    }
    throw new ApiError('NETWORK_ERROR', 'The CloudForge API could not be reached.', 0)
  }

  if (!response.ok) {
    let code = 'HTTP_ERROR'
    let message = `The request failed with status ${response.status}.`
    let requestId: string | undefined
    try {
      const payload = (await response.json()) as ErrorEnvelope
      if (payload.error) {
        code = payload.error.code ?? code
        message = payload.error.message ?? message
        requestId = payload.error.request_id
      }
    } catch {
      // Non-JSON error body; keep the generic message.
    }
    throw new ApiError(code, message, response.status, requestId)
  }

  if (response.status === 204) {
    return undefined as T
  }
  return (await response.json()) as T
}

export interface ValidationPayload {
  lab_id?: string
  networks: Array<{ name: string; cidr: string }>
  subnets: Array<{ name: string; network_name: string; cidr: string }>
}

export const api = {
  register(email: string, displayName: string, password: string): Promise<SessionResponse> {
    return request<SessionResponse>('/api/v1/auth/register', {
      method: 'POST',
      body: { email, display_name: displayName, password },
    })
  },

  login(email: string, password: string): Promise<SessionResponse> {
    return request<SessionResponse>('/api/v1/auth/login', {
      method: 'POST',
      body: { email, password },
    })
  },

  me(token: string): Promise<User> {
    return request<User>('/api/v1/auth/me', { token })
  },

  dashboard(token: string, signal?: AbortSignal): Promise<Dashboard> {
    return request<Dashboard>('/api/v1/dashboard', { token, signal })
  },

  engine(token: string): Promise<EngineInfo> {
    return request<EngineInfo>('/api/v1/system/engine', { token })
  },

  providers(token: string): Promise<{ providers: ProviderCapability[] }> {
    return request<{ providers: ProviderCapability[] }>('/api/v1/system/providers', { token })
  },

  validate(token: string, payload: ValidationPayload): Promise<ValidationResult> {
    return request<ValidationResult>('/api/v1/network/validate', {
      method: 'POST',
      token,
      body: payload,
    })
  },

  readyz(): Promise<Readyz> {
    return request<Readyz>('/readyz')
  },

  systemInfo(): Promise<SystemInfo> {
    return request<SystemInfo>('/api/v1/system/info')
  },

  health(): Promise<{ status: string }> {
    return request<{ status: string }>('/healthz')
  },
}

export type { ValidationIssue }

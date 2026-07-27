/**
 * Typed fetch client for the Guardrail backend.
 *
 * Guardrail authenticates operators with a single token by design — there are no
 * user accounts and no tenancy. That token is read from the environment and
 * attached here, so no caller ever builds an Authorization header by hand.
 *
 * Agent-plane calls (POST /v1/actions/evaluate) authenticate with that agent's
 * own key instead, passed per-request as an override.
 */

const BASE_URL = import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8080'

const OPERATOR_TOKEN = import.meta.env.VITE_OPERATOR_AUTH_TOKEN ?? ''

export class ApiError extends Error {
  status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

/**
 * @param authOverride bearer credential to use instead of the operator token,
 *   for agent-plane endpoints.
 */
async function request<T>(path: string, init: RequestInit = {}, authOverride?: string): Promise<T> {
  const token = authOverride ?? OPERATOR_TOKEN

  const res = await fetch(`${BASE_URL}${path}`, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...init.headers,
    },
  })

  if (!res.ok) {
    // The backend returns {"error": "..."} on every failure path; fall back to
    // the status line if a proxy returned something else.
    let message = `${init.method ?? 'GET'} ${path} failed (${res.status})`
    try {
      const body = (await res.json()) as { error?: string }
      if (body.error) message = body.error
    } catch {
      /* non-JSON error body */
    }
    throw new ApiError(message, res.status)
  }

  return res.status === 204 ? (undefined as T) : ((await res.json()) as T)
}

export const api = {
  get: <T>(path: string, auth?: string) => request<T>(path, {}, auth),
  post: <T>(path: string, body?: unknown, auth?: string) =>
    request<T>(path, { method: 'POST', body: JSON.stringify(body ?? {}) }, auth),
  put: <T>(path: string, body?: unknown, auth?: string) =>
    request<T>(path, { method: 'PUT', body: JSON.stringify(body ?? {}) }, auth),
  health: () => request<{ status: string }>('/healthz'),
}

/** True when an operator token is configured; the UI warns when it is not. */
export function hasOperatorToken(): boolean {
  return OPERATOR_TOKEN !== ''
}

export { BASE_URL }

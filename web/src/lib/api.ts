import * as session from '@/lib/session'

export class ApiError extends Error {
  readonly status: number
  readonly retryAfterSeconds: number | null
  readonly body: unknown

  constructor(status: number, message: string, retryAfterSeconds: number | null = null, body: unknown = null) {
    super(message)
    this.status = status
    this.retryAfterSeconds = retryAfterSeconds
    this.body = body
  }
}

type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

async function send(method: Method, path: string, body: unknown, token: string | null) {
  const headers: Record<string, string> = {}
  if (body instanceof Blob) headers['Content-Type'] = body.type
  else if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (token) headers.Authorization = `Bearer ${token}`
  return fetch(`/api${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : body instanceof Blob ? body : JSON.stringify(body),
  })
}

async function unwrap<T>(response: Response): Promise<T> {
  const text = await response.text()
  const envelope = text ? (JSON.parse(text) as { data?: unknown }) : null
  const data = envelope?.data
  if (!response.ok) {
    const message =
      data && typeof data === 'object' && 'message' in data && typeof data.message === 'string'
        ? data.message
        : `Request failed (${response.status})`
    const retryAfter =
      data && typeof data === 'object' && 'retry_after_seconds' in data && typeof data.retry_after_seconds === 'number'
        ? data.retry_after_seconds
        : null
    throw new ApiError(response.status, message, retryAfter, data)
  }
  return data as T
}

export async function publicRequest<T>(method: Method, path: string, body?: unknown): Promise<T> {
  return unwrap<T>(await send(method, path, body, null))
}

export async function request<T>(method: Method, path: string, body?: unknown): Promise<T> {
  let response = await send(method, path, body, await session.accessToken())
  if (response.status === 401) {
    response = await send(method, path, body, await session.accessToken({ forceRefresh: true }))
    if (response.status === 401) session.clear()
  }
  return unwrap<T>(response)
}

export function errorMessage(error: unknown) {
  if (typeof error === 'string') return error
  if (error instanceof ApiError || error instanceof session.SessionExpiredError) {
    return error.message.charAt(0).toUpperCase() + error.message.slice(1)
  }
  return 'Something went wrong. Try again.'
}

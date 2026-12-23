const STORAGE_KEY = 'mapache.session'
const REFRESH_LOCK = 'mapache.session.refresh'
const EXPIRY_MARGIN_MS = 30_000

type TokenResponse = {
  access_token: string
  expires_in: number
  refresh_token: string
  refresh_expires_at: string
}

type StoredSession = {
  accessToken: string
  accessExpiresAt: number
  refreshToken: string
  refreshExpiresAt: number
}

export class SessionExpiredError extends Error {
  constructor() {
    super('Your session has ended. Sign in again.')
  }
}

const listeners = new Set<() => void>()

function notify() {
  for (const listener of listeners) listener()
}

function read(): StoredSession | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    const session = JSON.parse(raw) as StoredSession
    return session.refreshExpiresAt > Date.now() ? session : null
  } catch {
    return null
  }
}

function write(session: StoredSession | null) {
  try {
    if (session) localStorage.setItem(STORAGE_KEY, JSON.stringify(session))
    else localStorage.removeItem(STORAGE_KEY)
  } catch {
    // Storage can be unavailable (private mode); the session then lasts only as long as this page.
  }
  memory = session
  notify()
}

let memory: StoredSession | null = read()

window.addEventListener('storage', (event) => {
  if (event.key !== STORAGE_KEY) return
  memory = read()
  notify()
})

function current() {
  const stored = read() ?? memory
  return stored && stored.refreshExpiresAt > Date.now() ? stored : null
}

export function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export function isSignedIn() {
  return current() !== null
}

export function store(tokens: TokenResponse) {
  write({
    accessToken: tokens.access_token,
    accessExpiresAt: Date.now() + tokens.expires_in * 1000,
    refreshToken: tokens.refresh_token,
    refreshExpiresAt: Date.parse(tokens.refresh_expires_at),
  })
}

export function clear() {
  if (current() || memory) write(null)
}

// The access token says whether the account's email is verified. Every
// service but auth refuses tokens that say it is not.
export function emailVerified() {
  const token = current()?.accessToken
  if (!token) return false
  try {
    const payload = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')
    return (JSON.parse(atob(payload)) as { email_verified?: boolean }).email_verified === true
  } catch {
    return false
  }
}

export function currentRefreshToken() {
  return current()?.refreshToken ?? null
}

function fresh(session: StoredSession) {
  return session.accessExpiresAt - EXPIRY_MARGIN_MS > Date.now()
}

export async function accessToken({ forceRefresh = false } = {}): Promise<string> {
  const session = current()
  if (!session) throw new SessionExpiredError()
  if (!forceRefresh && fresh(session)) return session.accessToken
  return refresh(forceRefresh ? session.accessToken : null)
}

// Refresh tokens are single use and reuse revokes the session, so every tab
// refreshes under one lock and rereads storage in case another tab already did.
async function refresh(rejected: string | null): Promise<string> {
  const run = async () => {
    const session = current()
    if (!session) throw new SessionExpiredError()
    if (fresh(session) && session.accessToken !== rejected) return session.accessToken

    const response = await fetch('/api/auth/refresh', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refresh_token: session.refreshToken }),
    })
    if (response.status === 401 || response.status === 403) {
      write(null)
      throw new SessionExpiredError()
    }
    if (!response.ok) throw new Error(`Could not refresh the session (${response.status})`)
    const body = (await response.json()) as { data: TokenResponse }
    store(body.data)
    return body.data.access_token
  }
  inflight ??= (navigator.locks ? navigator.locks.request(REFRESH_LOCK, run) : run()).finally(() => {
    inflight = null
  })
  return inflight
}

let inflight: Promise<string> | null = null

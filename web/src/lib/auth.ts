import { publicRequest, request } from '@/lib/api'
import * as session from '@/lib/session'

type TokenResponse = Parameters<typeof session.store>[0]

export async function login(email: string, password: string) {
  session.store(await publicRequest<TokenResponse>('POST', '/auth/login', { email, password }))
}

export async function register(email: string, password: string) {
  await publicRequest('POST', '/auth/register', { email, password })
  await login(email, password)
}

export async function logout() {
  const refreshToken = session.currentRefreshToken()
  session.clear()
  if (refreshToken) await publicRequest('POST', '/auth/logout', { refresh_token: refreshToken }).catch(() => {})
}

// Changing the password revokes every session, this one included, so sign
// straight back in with the new one.
export async function changePassword(email: string, currentPassword: string, newPassword: string) {
  await request('PUT', '/auth/password', { current_password: currentPassword, new_password: newPassword })
  await login(email, newPassword)
}

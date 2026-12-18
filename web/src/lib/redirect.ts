export const appHome = '/app'

// Only same-origin paths are followed after signing in, never another host.
export function safeRedirect(target: unknown) {
  return typeof target === 'string' && target.startsWith('/') && !target.startsWith('//') ? target : appHome
}

export function redirectSearch(search: Record<string, unknown>): { redirect?: string } {
  return typeof search.redirect === 'string' ? { redirect: search.redirect } : {}
}

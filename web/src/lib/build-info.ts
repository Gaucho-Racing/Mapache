const UNKNOWN = 'unknown'
const SHORT_LENGTH = 7

const commit: string = import.meta.env.VITE_GIT_SHA || UNKNOWN
const builtAt: string = import.meta.env.VITE_BUILD_TIME || UNKNOWN
const version: string = import.meta.env.VITE_VERSION || ''
const commitShort = commit.slice(0, SHORT_LENGTH)

function label(): string {
  if (version) return `Mapache v${version.replace(/^v/, '')}`
  if (commit !== UNKNOWN) return `Mapache Staging - ${commitShort}`
  return 'Mapache Development'
}

export const buildInfo = {
  commit,
  commitShort,
  builtAt: builtAt === UNKNOWN ? null : builtAt,
  label: label(),
}

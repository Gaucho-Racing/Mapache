const UNKNOWN = 'unknown'
const SHORT_LENGTH = 7
const REPOSITORY_URL = 'https://github.com/Gaucho-Racing/Mapache'

const commit: string = import.meta.env.VITE_GIT_SHA || UNKNOWN
const builtAt: string = import.meta.env.VITE_BUILD_TIME || UNKNOWN
const version: string = import.meta.env.VITE_VERSION || ''

export type BuildEnvironment = 'release' | 'staging' | 'development'

export const buildInfo = {
  commit,
  commitShort: commit.slice(0, SHORT_LENGTH),
  commitUrl: `${REPOSITORY_URL}/commit/${commit}`,
  builtAt: builtAt === UNKNOWN ? null : builtAt,
  version: version ? `v${version.replace(/^v/, '')}` : null,
  environment: (version ? 'release' : commit !== UNKNOWN ? 'staging' : 'development') as BuildEnvironment,
}

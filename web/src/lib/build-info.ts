const UNKNOWN = 'unknown'
const SHORT_LENGTH = 7

const commit: string = import.meta.env.VITE_GIT_SHA || UNKNOWN
const builtAt: string = import.meta.env.VITE_BUILD_TIME || UNKNOWN

export const buildInfo = {
  commit,
  commitShort: commit.slice(0, SHORT_LENGTH),
  builtAt: builtAt === UNKNOWN ? null : builtAt,
}

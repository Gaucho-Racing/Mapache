import { useCallback, useSyncExternalStore, type RefObject } from 'react'

const mediaEvents = [
  'loadstart',
  'loadeddata',
  'waiting',
  'seeking',
  'seeked',
  'canplay',
  'playing',
  'pause',
  'emptied',
  'error',
] as const

const isLoading = (media: HTMLMediaElement) => {
  if (media.error) return false
  if (media.seeking || media.readyState < HTMLMediaElement.HAVE_CURRENT_DATA) return true
  return !media.paused && media.readyState < HTMLMediaElement.HAVE_FUTURE_DATA
}

/** Whether the video is waiting on data it needs to show or keep playing. */
export function useMediaLoading(media: RefObject<HTMLMediaElement | null>, enabled = true) {
  const subscribe = useCallback(
    (onChange: () => void) => {
      const element = media.current
      if (!element) return () => {}
      for (const event of mediaEvents) element.addEventListener(event, onChange)
      return () => {
        for (const event of mediaEvents) element.removeEventListener(event, onChange)
      }
    },
    [media],
  )
  const loading = useSyncExternalStore(subscribe, () => (media.current ? isLoading(media.current) : false))
  return enabled && loading
}

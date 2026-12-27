import Hls, { type Fragment, type HlsConfig, type Level } from 'hls.js'

export type Picture = { width: number; height: number; frameRate: number | null }

export type QualityOption = Picture & { level: number; label: string }

export type QualityState = {
  options: QualityOption[]
  /** The level picked, or -1 for automatic. */
  selected: number
  /** The level on screen, once one is. */
  playing: number | null
  /** That level's picture. */
  picture: Picture | null
  /** The original as recorded, when the video has renditions. */
  source: Picture | null
  /** What hls.js estimates the connection carries, in bits per second. */
  bandwidth: number | null
}

export const noQuality: QualityState = {
  options: [],
  selected: -1,
  playing: null,
  picture: null,
  source: null,
  bandwidth: null,
}

let lastBandwidth: number | null = null

/**
 * The first video starts on the smallest rendition so its first frame comes
 * quickly; later ones start where the connection measured so far allows.
 */
export function startingQuality(): Partial<HlsConfig> {
  return lastBandwidth === null ? { startLevel: 0 } : { startLevel: -1, abrEwmaDefaultEstimate: lastBandwidth }
}

const pictureOf = (level: Level): Picture => ({
  width: level.width,
  height: level.height,
  frameRate: level.frameRate > 0 ? level.frameRate : null,
})

const variantName = (level: Level) => level.uri.match(/\/playlists\/([^/?]+)\.m3u8/)?.[1] ?? null

const bufferedEnd = (media: HTMLMediaElement) => {
  const t = media.currentTime
  for (let i = 0; i < media.buffered.length; i++) {
    if (media.buffered.start(i) <= t + 0.1 && t <= media.buffered.end(i)) return media.buffered.end(i)
  }
  return t
}

const fragmentAt = (fragments: Fragment[], time: number) =>
  fragments.find((f) => f.start <= time + 0.05 && time + 0.05 < f.start + f.duration)

// QualityControl offers a video's renditions and its original. Automatic
// selection never picks the original, which is far larger than any
// rendition, and can be held to the smallest rendition while the footage is
// only being skimmed, and is held to the player's size otherwise. Stretches
// not transcoded yet are gaps in every rendition, which hls.js never falls
// back from on its own, so they are bridged with the original whether the
// quality is automatic or picked.
export class QualityControl {
  private state: QualityState = noQuality
  private original = -1
  /** Rendition levels, smallest first. */
  private renditions: number[] = []
  private observer: ResizeObserver | null = null
  private skimming = false
  private bridging = false
  private readonly minAutoBitrate: number
  private readonly gapCheck: ReturnType<typeof setInterval>
  private readonly hls: Hls
  private readonly onChange: (state: QualityState) => void

  constructor(hls: Hls, onChange: (state: QualityState) => void) {
    this.hls = hls
    this.onChange = onChange
    this.minAutoBitrate = hls.config.minAutoBitrate
    // Gaps penalize a rendition like a failed load, and penalties never expire by default.
    hls.config.errorPenaltyExpireMs = 10_000
    this.gapCheck = setInterval(this.checkGaps, 250)
    hls.on(Hls.Events.MANIFEST_PARSED, this.parsed)
    hls.on(Hls.Events.LEVELS_UPDATED, this.parsed)
    hls.on(Hls.Events.LEVEL_SWITCHED, this.switched)
    hls.on(Hls.Events.FRAG_BUFFERED, this.measured)
    hls.on(Hls.Events.MEDIA_ATTACHED, this.attached)
    hls.on(Hls.Events.MEDIA_DETACHING, this.detaching)
    if (hls.media) this.attached(null, { media: hls.media })
  }

  private attached = (_: unknown, data: { media: HTMLMediaElement }) => {
    this.observer?.disconnect()
    this.observer = new ResizeObserver(() => this.applyCap())
    this.observer.observe(data.media)
  }

  private detaching = () => {
    this.observer?.disconnect()
    this.observer = null
  }

  private parsed = () => {
    const levels = this.hls.levels
    if (levels.length < 2) {
      this.update({ ...noQuality, playing: this.state.playing, picture: this.state.picture })
      return
    }
    const named = levels.map((level, index) => ({ index, level, name: variantName(level) }))
    this.original = named.find((l) => l.name === 'original')?.index ?? -1
    const renditions = named.filter((l) => l.index !== this.original).sort((a, b) => b.level.height - a.level.height)
    this.renditions = renditions.map((r) => r.index).reverse()
    const options: QualityOption[] = renditions.map((r) => ({
      level: r.index,
      label: r.name ?? `${r.level.height}p`,
      ...pictureOf(r.level),
    }))
    const original = levels[this.original]
    if (original) options.push({ level: this.original, label: 'Original', ...pictureOf(original) })
    this.applyCap()
    this.update({ ...this.state, options, source: original ? pictureOf(original) : null })
  }

  private switched = (_: unknown, data: { level: number }) => {
    const level = this.hls.levels[data.level]
    this.update({ ...this.state, playing: data.level, picture: level ? pictureOf(level) : null })
  }

  private measured = () => {
    const bandwidth = Math.round(this.hls.bandwidthEstimate)
    lastBandwidth = bandwidth
    if (bandwidth !== this.state.bandwidth) this.update({ ...this.state, bandwidth })
  }

  private renditionFragments() {
    const levels = this.hls.levels
    const loading = this.hls.loadLevel
    if (loading !== this.original && levels[loading]?.details) return levels[loading].details.fragments
    return levels.find((level, index) => index !== this.original && level.details)?.details?.fragments
  }

  private checkGaps = () => {
    const media = this.hls.media
    const picked = this.state.selected
    const fragments =
      picked === -1
        ? this.renditionFragments()
        : picked === this.original
          ? undefined
          : this.hls.levels[picked]?.details?.fragments
    if (this.original < 0 || !media || !fragments) {
      this.setBridging(false)
      return
    }
    const next = fragmentAt(fragments, bufferedEnd(media))
    if (next) this.setBridging(next.gap === true)
  }

  private setBridging(bridging: boolean) {
    if (this.bridging === bridging) return
    this.bridging = bridging
    const picked = this.state.selected
    if (picked !== -1) {
      this.hls.loadLevel = bridging ? this.original : picked
      return
    }
    const original = this.hls.levels[this.original]
    this.hls.config.minAutoBitrate = bridging && original ? original.maxBitrate : this.minAutoBitrate
    this.applyCap()
  }

  private fitsPlayer() {
    const media = this.hls.media
    if (!media || this.renditions.length === 0) return -1
    const scale = Math.min(window.devicePixelRatio || 1, this.hls.config.maxDevicePixelRatio)
    const width = media.clientWidth * scale
    const height = media.clientHeight * scale
    const levels = this.hls.levels
    return (
      this.renditions.find((index) => levels[index].width >= width || levels[index].height >= height) ??
      this.renditions[this.renditions.length - 1]
    )
  }

  private applyCap() {
    if (this.renditions.length === 0) return
    if (this.bridging) this.hls.autoLevelCapping = this.original
    else if (this.skimming) this.hls.autoLevelCapping = this.renditions[0]
    else this.hls.autoLevelCapping = this.fitsPlayer()
  }

  private update(state: QualityState) {
    this.state = state
    this.onChange(state)
  }

  select(level: number) {
    this.bridging = false
    this.hls.config.minAutoBitrate = this.minAutoBitrate
    this.hls.currentLevel = level
    this.update({ ...this.state, selected: level })
    this.applyCap()
  }

  /** While skimming, automatic selection loads the smallest rendition. */
  setSkimming(skimming: boolean) {
    if (this.skimming === skimming) return
    this.skimming = skimming
    this.applyCap()
  }

  destroy() {
    clearInterval(this.gapCheck)
    this.detaching()
    this.hls.off(Hls.Events.MANIFEST_PARSED, this.parsed)
    this.hls.off(Hls.Events.LEVELS_UPDATED, this.parsed)
    this.hls.off(Hls.Events.LEVEL_SWITCHED, this.switched)
    this.hls.off(Hls.Events.FRAG_BUFFERED, this.measured)
    this.hls.off(Hls.Events.MEDIA_ATTACHED, this.attached)
    this.hls.off(Hls.Events.MEDIA_DETACHING, this.detaching)
  }
}

/**
 * Calls back with the fragments of the level hls.js is loading. A VOD level
 * switched back to keeps the playlist it already loaded, so its fragments
 * come from the switch rather than a fresh load.
 */
export function followLevelFragments(hls: Hls, onFragments: (fragments: Fragment[]) => void): () => void {
  let loading = -1
  const switching = (_: unknown, data: { level: number }) => {
    loading = data.level
    const details = hls.levels[data.level]?.details
    if (details) onFragments(details.fragments)
  }
  const loaded = (_: unknown, data: { level: number; details: { fragments: Fragment[] } }) => {
    if (loading === -1 || data.level === loading) onFragments(data.details.fragments)
  }
  hls.on(Hls.Events.LEVEL_SWITCHING, switching)
  hls.on(Hls.Events.LEVEL_LOADED, loaded)
  return () => {
    hls.off(Hls.Events.LEVEL_SWITCHING, switching)
    hls.off(Hls.Events.LEVEL_LOADED, loaded)
  }
}

export function qualityLabel(state: QualityState) {
  const playing = state.options.find((o) => o.level === state.playing)?.label
  if (state.selected === -1) return playing ? `Auto · ${playing}` : 'Auto'
  return state.options.find((o) => o.level === state.selected)?.label ?? 'Auto'
}

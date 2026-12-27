import Hls, { type Level } from 'hls.js'

export type QualityOption = { level: number; label: string }

export type QualityState = {
  options: QualityOption[]
  /** The level picked, or -1 for automatic. */
  selected: number
  /** The level on screen, once one is. */
  playing: number | null
}

export const noQuality: QualityState = { options: [], selected: -1, playing: null }

const variantName = (level: Level) => level.uri.match(/\/playlists\/([^/?]+)\.m3u8/)?.[1] ?? null

// QualityControl offers a video's renditions and its original. Automatic
// selection never picks the original, which is far larger than any
// rendition, and can be held to the smallest rendition while the footage is
// only being skimmed.
export class QualityControl {
  private state: QualityState = noQuality
  private original = -1
  private lowest = -1
  private cap = -1
  private skimming = false
  private readonly hls: Hls
  private readonly onChange: (state: QualityState) => void

  constructor(hls: Hls, onChange: (state: QualityState) => void) {
    this.hls = hls
    this.onChange = onChange
    hls.on(Hls.Events.MANIFEST_PARSED, this.parsed)
    hls.on(Hls.Events.LEVELS_UPDATED, this.parsed)
    hls.on(Hls.Events.LEVEL_SWITCHED, this.switched)
  }

  private parsed = () => {
    const levels = this.hls.levels
    if (levels.length < 2) {
      this.update({ ...noQuality })
      return
    }
    const named = levels.map((level, index) => ({ index, level, name: variantName(level) }))
    this.original = named.find((l) => l.name === 'original')?.index ?? -1
    const renditions = named.filter((l) => l.index !== this.original).sort((a, b) => b.level.height - a.level.height)
    this.lowest = renditions.at(-1)?.index ?? -1
    this.cap = renditions.length > 0 ? Math.max(...renditions.map((r) => r.index)) : -1
    const options = renditions.map((r) => ({ level: r.index, label: r.name ?? `${r.level.height}p` }))
    if (this.original >= 0) options.push({ level: this.original, label: 'Original' })
    this.applyCap()
    this.update({ ...this.state, options })
  }

  private switched = (_: unknown, data: { level: number }) => this.update({ ...this.state, playing: data.level })

  private applyCap() {
    this.hls.autoLevelCapping = this.skimming && this.lowest >= 0 ? this.lowest : this.cap
  }

  private update(state: QualityState) {
    this.state = state
    this.onChange(state)
  }

  select(level: number) {
    this.hls.currentLevel = level
    this.update({ ...this.state, selected: level })
  }

  /** While skimming, automatic selection loads the smallest rendition. */
  setSkimming(skimming: boolean) {
    if (this.skimming === skimming) return
    this.skimming = skimming
    this.applyCap()
  }

  destroy() {
    this.hls.off(Hls.Events.MANIFEST_PARSED, this.parsed)
    this.hls.off(Hls.Events.LEVELS_UPDATED, this.parsed)
    this.hls.off(Hls.Events.LEVEL_SWITCHED, this.switched)
  }
}

export function qualityLabel(state: QualityState) {
  const playing = state.options.find((o) => o.level === state.playing)?.label
  if (state.selected === -1) return playing ? `Auto · ${playing}` : 'Auto'
  return state.options.find((o) => o.level === state.selected)?.label ?? 'Auto'
}

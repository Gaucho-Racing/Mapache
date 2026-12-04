import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'

export type Corners = 'square' | 'rounded'
export type Font = 'system' | 'inter' | 'geist' | 'plex' | 'barlow' | 'titillium' | 'space'

export const fonts: { value: Font; label: string; mono: string }[] = [
  { value: 'geist', label: 'Geist', mono: 'Geist Mono' },
  { value: 'inter', label: 'Inter', mono: 'JetBrains Mono' },
  { value: 'plex', label: 'IBM Plex Sans', mono: 'IBM Plex Mono' },
  { value: 'barlow', label: 'Barlow', mono: 'JetBrains Mono' },
  { value: 'titillium', label: 'Titillium Web', mono: 'JetBrains Mono' },
  { value: 'space', label: 'Space Grotesk', mono: 'Space Mono' },
  { value: 'system', label: 'System', mono: 'System mono' },
]

const DEFAULTS = { corners: 'square' as Corners, font: 'geist' as Font }

type DesignContextValue = {
  corners: Corners
  font: Font
  setCorners: (corners: Corners) => void
  setFont: (font: Font) => void
}

const DesignContext = createContext<DesignContextValue | null>(null)

function stored<T extends string>(key: string, allowed: readonly T[], fallback: T): T {
  try {
    const value = localStorage.getItem(key)
    return allowed.includes(value as T) ? (value as T) : fallback
  } catch {
    return fallback
  }
}

function persist(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    // Storage can be unavailable (private mode); the choice still applies for this visit.
  }
}

export function DesignProvider({ children }: { children: ReactNode }) {
  const [corners, setCornersState] = useState<Corners>(() =>
    stored('mapache-corners', ['square', 'rounded'], DEFAULTS.corners),
  )
  const [font, setFontState] = useState<Font>(() =>
    stored(
      'mapache-font',
      fonts.map((f) => f.value),
      DEFAULTS.font,
    ),
  )

  useEffect(() => {
    document.documentElement.dataset.corners = corners
    document.documentElement.dataset.font = font
  }, [corners, font])

  const value: DesignContextValue = {
    corners,
    font,
    setCorners: (next) => {
      persist('mapache-corners', next)
      setCornersState(next)
    },
    setFont: (next) => {
      persist('mapache-font', next)
      setFontState(next)
    },
  }
  return <DesignContext.Provider value={value}>{children}</DesignContext.Provider>
}

export function useDesign() {
  const context = useContext(DesignContext)
  if (!context) throw new Error('useDesign must be used inside DesignProvider')
  return context
}

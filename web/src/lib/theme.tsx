import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from 'react'

export type Theme = 'light' | 'dark' | 'system'

const STORAGE_KEY = 'mapache-theme'
const DEFAULT_THEME: Theme = 'dark'

type ThemeContextValue = { theme: Theme; setTheme: (theme: Theme) => void; forceDark: () => () => void }

const ThemeContext = createContext<ThemeContextValue | null>(null)

function readTheme(): Theme {
  try {
    const stored = localStorage.getItem(STORAGE_KEY)
    return stored === 'light' || stored === 'dark' || stored === 'system' ? stored : DEFAULT_THEME
  } catch {
    return DEFAULT_THEME
  }
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(readTheme)
  const [forced, setForced] = useState(0)

  useEffect(() => {
    const media = matchMedia('(prefers-color-scheme: dark)')
    const apply = () => {
      const dark = forced > 0 || theme === 'dark' || (theme === 'system' && media.matches)
      document.documentElement.classList.toggle('dark', dark)
    }
    apply()
    if (theme !== 'system') return
    media.addEventListener('change', apply)
    return () => media.removeEventListener('change', apply)
  }, [theme, forced])

  const setTheme = useCallback((next: Theme) => {
    try {
      localStorage.setItem(STORAGE_KEY, next)
    } catch {
      // Storage can be unavailable (private mode); the choice still applies for this visit.
    }
    setThemeState(next)
  }, [])

  const forceDark = useCallback(() => {
    setForced((n) => n + 1)
    return () => setForced((n) => n - 1)
  }, [])

  return <ThemeContext.Provider value={{ theme, setTheme, forceDark }}>{children}</ThemeContext.Provider>
}

export function useTheme() {
  const context = useContext(ThemeContext)
  if (!context) throw new Error('useTheme must be used inside ThemeProvider')
  return context
}

// The landing and sign-in pages are always dark, whatever the saved theme.
// Keep in sync with FORCED_DARK_PATHS in index.html.
export function useForceDark() {
  const { forceDark } = useTheme()
  useEffect(forceDark, [forceDark])
}

function subscribeDark(onChange: () => void) {
  const observer = new MutationObserver(onChange)
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
  return () => observer.disconnect()
}

export function useIsDark() {
  return useSyncExternalStore(subscribeDark, () => document.documentElement.classList.contains('dark'))
}

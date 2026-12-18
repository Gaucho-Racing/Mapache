import { Link, createFileRoute } from '@tanstack/react-router'
import { ArrowRight, ArrowUpRight } from 'lucide-react'
import { useSyncExternalStore } from 'react'
import { ThemeToggle } from '@/components/app/theme-toggle'
import { LineChart } from '@/components/charts/line-chart'
import { lastSeconds, live, sectors, speed, time } from '@/components/dashboard/mock-data'
import { LiveDot } from '@/components/dashboard/status'
import { Readout, ShiftLights } from '@/components/hud/instruments'
import { TimingBar, TimingValue } from '@/components/hud/timing'
import { Button } from '@/components/ui/button'
import { isSignedIn, subscribe } from '@/lib/session'

export const Route = createFileRoute('/')({
  component: Landing,
})

const GITHUB_URL = 'https://github.com/Gaucho-Racing/Mapache'
const YEAR = new Date().getFullYear()

const features = [
  {
    title: 'Live telemetry',
    body: 'Every channel from the car, streamed to the pit wall and anywhere else the team is watching.',
  },
  {
    title: 'Sessions and laps',
    body: 'Each run is recorded as a session you can replay, compare, and split lap by lap and sector by sector.',
  },
  {
    title: 'Signal explorer',
    body: 'Search the thousands of signals the car produces and overlay any of them on a shared timeline.',
  },
  { title: 'Dashboards', body: 'Build the views each subsystem lives in, from battery thermals to suspension travel.' },
  {
    title: 'Queries and exports',
    body: 'Pull exactly the window and channels you need and take them into your own analysis.',
  },
  {
    title: 'Built for the team',
    body: 'Drivers, engineers, and leads looking at the same numbers, in the same place.',
  },
]

function Landing() {
  const signedIn = useSyncExternalStore(subscribe, isSignedIn)

  return (
    <div className="min-h-svh">
      <header className="sticky top-0 z-20 border-b bg-background/80 backdrop-blur">
        <div className="mx-auto flex h-14 max-w-6xl items-center gap-4 px-4 sm:px-6">
          <a href="/" className="flex items-center gap-2.5 font-semibold">
            <img src="/mapache.png" alt="" className="h-7 w-auto" />
            <span className="font-display text-[28px] leading-none font-bold">Mapache</span>
          </a>
          <nav className="ml-auto flex items-center gap-1 text-sm">
            <Button asChild variant="ghost" size="sm" className="hidden sm:inline-flex">
              <a href="#features">Features</a>
            </Button>
            <Button asChild variant="ghost" size="sm" className="hidden sm:inline-flex">
              <a href={GITHUB_URL} target="_blank" rel="noreferrer">
                GitHub <ArrowUpRight />
              </a>
            </Button>
            <ThemeToggle />
            {signedIn ? (
              <Button asChild size="sm" className="ml-1">
                <Link to="/app">
                  Dashboard <ArrowRight />
                </Link>
              </Button>
            ) : (
              <Button asChild size="sm" className="ml-1">
                <Link to="/login">
                  Sign in <ArrowRight />
                </Link>
              </Button>
            )}
          </nav>
        </div>
      </header>

      <main>
        <section className="relative overflow-hidden">
          <div
            aria-hidden
            className="absolute inset-x-0 -top-48 -z-10 mx-auto h-96 max-w-4xl rounded-full bg-linear-to-r from-gr-pink/20 to-gr-purple/20 blur-3xl"
          />
          <div className="mx-auto grid max-w-6xl items-center gap-12 px-4 pt-16 pb-24 sm:px-6 lg:grid-cols-2 lg:pt-24">
            <div className="space-y-6">
              <span className="inline-flex items-center gap-2 rounded-full border bg-panel px-3 py-1 text-xs text-muted-foreground">
                <span className="size-1.5 rounded-full bg-hud" />
                v4 · early alpha
              </span>
              <h1 className="text-5xl font-semibold tracking-tight text-balance sm:text-6xl">
                Data at <span className="text-brand">race pace</span>
              </h1>
              <p className="max-w-lg text-lg text-pretty text-muted-foreground">
                Mapache is Gaucho Racing&apos;s telemetry and data analytics platform. Every signal from the car, live
                on the pit wall and saved for every lap after.
              </p>
              <div className="flex flex-wrap gap-3">
                <Button asChild size="lg">
                  <Link to="/app">
                    Open dashboard <ArrowRight />
                  </Link>
                </Button>
                <Button asChild size="lg" variant="outline">
                  <a href={GITHUB_URL} target="_blank" rel="noreferrer">
                    View on GitHub <ArrowUpRight />
                  </a>
                </Button>
              </div>
            </div>

            <div className="overflow-hidden rounded-2xl border bg-panel shadow-2xl shadow-gr-purple/10">
              <div className="flex h-11 items-center gap-2.5 border-b px-4 text-sm">
                <span className="font-semibold">{live.vehicle}</span>
                <span className="text-muted-foreground">{live.session}</span>
                <span className="ml-auto flex items-center gap-1.5 text-xs font-medium text-status-good">
                  <LiveDot className="size-1.5" />
                  Live
                </span>
              </div>
              <div className="space-y-5 p-5">
                <ShiftLights rpm={live.rpm} max={live.maxRpm} />
                <div className="flex items-end justify-between gap-4">
                  <Readout label="Speed" value={speed[speed.length - 1].toFixed(1)} unit="mph" size="xl" />
                  <div className="grid grid-cols-2 gap-x-6 gap-y-3 text-right">
                    <Readout label="Lap" value={String(live.lap)} size="sm" />
                    <Readout label="Gear" value={String(live.gear)} size="sm" />
                    <div className="col-span-2 flex flex-col gap-1">
                      <span className="text-xs text-muted-foreground">Best</span>
                      <TimingValue value={live.bestLap} timing="best" className="text-lg font-semibold" />
                    </div>
                  </div>
                </div>
                <LineChart
                  x={lastSeconds(time, 90)}
                  series={[{ key: 'speed', label: 'Speed', color: 'var(--series-1)', values: lastSeconds(speed, 90) }]}
                  domain={[0, 80]}
                  unit="mph"
                  decimals={1}
                  height={110}
                  showXAxis={false}
                />
                <div className="grid grid-cols-3 gap-px overflow-hidden rounded-lg border bg-border">
                  {sectors.map((s) => (
                    <div key={s.label} className="space-y-1.5 bg-panel px-3 py-2">
                      <div className="text-xs text-muted-foreground">{s.label}</div>
                      <TimingValue value={s.time} timing={s.timing} className="font-semibold" />
                      <TimingBar timing={s.timing} />
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </div>
        </section>

        <section id="features" className="mx-auto max-w-6xl scroll-mt-16 px-4 py-24 sm:px-6">
          <div className="mb-12 max-w-2xl space-y-3">
            <h2 className="text-3xl font-semibold tracking-tight">From the track to the data</h2>
            <p className="text-muted-foreground">
              Everything the team needs to understand how the car is performing, in one platform.
            </p>
          </div>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {features.map((feature, i) => (
              <div
                key={feature.title}
                className="group space-y-3 rounded-xl border bg-panel p-6 shadow-xs transition-colors hover:border-hud/40"
              >
                <span className="font-display text-sm font-semibold text-subtle-foreground transition-colors group-hover:text-hud">
                  {String(i + 1).padStart(2, '0')}
                </span>
                <h3 className="font-semibold">{feature.title}</h3>
                <p className="text-sm text-muted-foreground">{feature.body}</p>
              </div>
            ))}
          </div>
        </section>

        <section className="mx-auto max-w-6xl px-4 pb-24 sm:px-6">
          <div className="flex flex-col items-center gap-8 rounded-2xl border bg-panel p-8 text-center shadow-xs sm:flex-row sm:p-10 sm:text-left">
            <img src="/gr-logo.png" alt="Gaucho Racing" className="size-28 shrink-0" />
            <div className="space-y-2">
              <h2 className="text-2xl font-semibold tracking-tight">Built by Gaucho Racing</h2>
              <p className="max-w-2xl text-muted-foreground">
                Mapache is designed, built, and run by the students of Gaucho Racing, UC Santa Barbara&apos;s Formula
                SAE team. It&apos;s open source, so you can see exactly how it works.
              </p>
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t">
        <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-2 px-4 py-8 text-sm text-muted-foreground sm:flex-row sm:px-6">
          <span>© {YEAR} Gaucho Racing</span>
          <a href={GITHUB_URL} target="_blank" rel="noreferrer" className="hover:text-foreground">
            Source on GitHub
          </a>
        </div>
      </footer>
    </div>
  )
}

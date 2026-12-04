import { Link, createFileRoute } from '@tanstack/react-router'
import { ArrowRight, ArrowUpRight } from 'lucide-react'
import { LineChart } from '@/components/charts/line-chart'
import { lastSeconds, live, sectors, speed, time } from '@/components/dashboard/mock-data'
import { Readout, ShiftLights } from '@/components/hud/instruments'
import { TimingBar, TimingValue } from '@/components/hud/timing'
import { Button } from '@/components/ui/button'
import { ThemeToggle } from '@/components/app/theme-toggle'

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
  return (
    <div className="min-h-svh bg-grid">
      <header className="sticky top-0 z-20 border-b bg-panel/85 backdrop-blur">
        <div className="mx-auto flex h-14 max-w-7xl items-center gap-6 px-4 sm:px-6">
          <a href="/" className="flex items-center gap-3">
            <span className="flex size-8 items-center justify-center bg-linear-to-br from-gr-pink to-gr-purple">
              <img src="/mapache.png" alt="" className="h-3.5 w-auto brightness-0 invert" />
            </span>
            <span className="font-display text-lg font-bold tracking-[0.12em] uppercase">Mapache</span>
          </a>
          <nav className="ml-auto flex items-center gap-1">
            <a href="#features" className="hidden px-3 py-2 label-mono hover:text-foreground sm:block">
              Features
            </a>
            <a
              href={GITHUB_URL}
              target="_blank"
              rel="noreferrer"
              className="hidden px-3 py-2 label-mono hover:text-foreground sm:block"
            >
              Source
            </a>
            <ThemeToggle />
            <Button asChild size="sm" className="ml-2 font-mono text-xs tracking-widest uppercase">
              <Link to="/dashboard">
                Dashboard <ArrowRight />
              </Link>
            </Button>
          </nav>
        </div>
        <div className="h-0.5 bg-linear-to-r from-gr-pink via-gr-purple to-transparent" />
      </header>

      <main>
        <section className="mx-auto grid max-w-7xl items-center gap-12 px-4 pt-16 pb-20 sm:px-6 lg:grid-cols-[1.1fr_1fr] lg:pt-24">
          <div className="space-y-8">
            <p className="flex flex-wrap items-center gap-x-3 gap-y-1 label-mono">
              <span className="size-1.5 bg-hud" />
              Gaucho Racing
              <span className="text-subtle-foreground">/</span>
              Telemetry platform
              <span className="text-subtle-foreground">/</span>
              v4 alpha
            </p>
            <h1 className="font-display text-6xl leading-[0.9] font-bold tracking-tight uppercase sm:text-8xl">
              Data at
              <br />
              <span className="text-brand">race pace.</span>
            </h1>
            <p className="max-w-lg text-lg text-pretty text-muted-foreground">
              Mapache is Gaucho Racing&apos;s telemetry and data analytics platform. Every signal from the car, live on
              the pit wall and saved for every lap after.
            </p>
            <div className="flex flex-wrap gap-3">
              <Button asChild size="lg" className="font-mono text-xs tracking-widest uppercase">
                <Link to="/dashboard">
                  Open dashboard <ArrowRight />
                </Link>
              </Button>
              <Button asChild size="lg" variant="outline" className="font-mono text-xs tracking-widest uppercase">
                <a href={GITHUB_URL} target="_blank" rel="noreferrer">
                  View source <ArrowUpRight />
                </a>
              </Button>
            </div>
          </div>

          <div className="hud-corners border bg-panel shadow-2xl shadow-gr-purple/10">
            <div className="flex h-9 items-center gap-3 border-b px-3">
              <span className="size-1.5 bg-hud" />
              <span className="label-mono text-foreground">{live.vehicle}</span>
              <span className="label-mono">{live.session}</span>
              <span className="ml-auto label-mono text-status-good">● Live</span>
            </div>
            <div className="space-y-5 p-5">
              <ShiftLights rpm={live.rpm} max={live.maxRpm} />
              <div className="flex items-end justify-between gap-4">
                <Readout label="Speed" value={speed[speed.length - 1].toFixed(1)} unit="mph" size="xl" />
                <div className="grid grid-cols-2 gap-x-6 gap-y-3 text-right">
                  <Readout label="Lap" value={String(live.lap)} size="sm" />
                  <Readout label="Gear" value={String(live.gear)} size="sm" />
                  <div className="col-span-2 flex flex-col gap-1">
                    <span className="label-mono">Best</span>
                    <TimingValue value={live.bestLap} timing="best" className="font-display text-xl font-semibold" />
                  </div>
                </div>
              </div>
              <LineChart
                x={lastSeconds(time, 90)}
                series={[{ key: 'speed', label: 'Speed', color: 'var(--series-1)', values: lastSeconds(speed, 90) }]}
                domain={[0, 80]}
                unit="mph"
                decimals={1}
                height={120}
                showXAxis={false}
              />
              <div className="grid grid-cols-3 gap-px border bg-border">
                {sectors.map((s) => (
                  <div key={s.label} className="space-y-1.5 bg-panel px-3 py-2">
                    <div className="label-mono">{s.label}</div>
                    <TimingValue value={s.time} timing={s.timing} className="font-display font-semibold" />
                    <TimingBar timing={s.timing} />
                  </div>
                ))}
              </div>
            </div>
          </div>
        </section>

        <div className="relative h-10 overflow-hidden border-y bg-panel text-hud/25">
          <div className="absolute inset-0 bg-stripes" />
          <div className="relative mx-auto flex h-full max-w-7xl items-center justify-between gap-6 overflow-hidden px-4 sm:px-6">
            {['Live telemetry', 'Sessions', 'Signals', 'Dashboards', 'Queries'].map((t) => (
              <span key={t} className="bg-panel px-2 label-mono whitespace-nowrap text-foreground">
                {t}
              </span>
            ))}
          </div>
        </div>

        <section id="features" className="mx-auto max-w-7xl scroll-mt-16 px-4 py-24 sm:px-6">
          <div className="mb-12 flex flex-wrap items-end justify-between gap-6">
            <div className="space-y-3">
              <p className="label-mono">Capabilities</p>
              <h2 className="font-display text-4xl font-bold tracking-tight uppercase sm:text-5xl">
                From track to data
              </h2>
            </div>
            <p className="max-w-md text-muted-foreground">
              Everything the team needs to understand how the car is performing, in one platform.
            </p>
          </div>
          <div className="grid gap-px border bg-border sm:grid-cols-2 lg:grid-cols-3">
            {features.map((feature, i) => (
              <div key={feature.title} className="group space-y-4 bg-panel p-6 transition-colors hover:bg-panel-raised">
                <div className="flex items-center justify-between">
                  <span className="font-display text-3xl font-bold text-subtle-foreground transition-colors group-hover:text-hud">
                    {String(i + 1).padStart(2, '0')}
                  </span>
                  <span className="h-px w-12 bg-border-strong transition-all group-hover:w-20 group-hover:bg-hud" />
                </div>
                <h3 className="font-display text-xl font-semibold tracking-wide uppercase">{feature.title}</h3>
                <p className="text-sm text-muted-foreground">{feature.body}</p>
              </div>
            ))}
          </div>
        </section>

        <section className="mx-auto max-w-7xl px-4 pb-24 sm:px-6">
          <div className="hud-corners flex flex-col items-center gap-8 border bg-panel p-8 sm:flex-row sm:p-10">
            <img src="/gr-logo.png" alt="Gaucho Racing" className="size-28 shrink-0" />
            <div className="space-y-3 text-center sm:text-left">
              <p className="label-mono">Built in house</p>
              <h2 className="font-display text-3xl font-bold tracking-tight uppercase">Built by Gaucho Racing</h2>
              <p className="max-w-2xl text-muted-foreground">
                Mapache is designed, built, and run by the students of Gaucho Racing, UC Santa Barbara&apos;s Formula
                SAE team. It&apos;s open source, so you can see exactly how it works.
              </p>
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t bg-panel">
        <div className="mx-auto flex max-w-7xl flex-col items-center justify-between gap-2 px-4 py-6 sm:flex-row sm:px-6">
          <span className="label-mono">© {YEAR} Gaucho Racing</span>
          <a href={GITHUB_URL} target="_blank" rel="noreferrer" className="label-mono hover:text-foreground">
            Source on GitHub
          </a>
        </div>
      </footer>
    </div>
  )
}

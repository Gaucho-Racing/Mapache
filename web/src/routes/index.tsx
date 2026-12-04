import { Link, createFileRoute } from '@tanstack/react-router'
import { Activity, ArrowUpRight, Database, Flag, LayoutDashboard, Search, Users, type LucideIcon } from 'lucide-react'
import { TelemetryPreview } from '@/components/landing/telemetry-preview'
import { Button } from '@/components/ui/button'

export const Route = createFileRoute('/')({
  component: Landing,
})

const GITHUB_URL = 'https://github.com/Gaucho-Racing/Mapache'
const YEAR = new Date().getFullYear()

const features: { icon: LucideIcon; title: string; body: string }[] = [
  {
    icon: Activity,
    title: 'Live telemetry',
    body: 'Watch every signal from the car as it happens, from the pits or from across the country.',
  },
  {
    icon: Search,
    title: 'Signal explorer',
    body: 'Find any of the thousands of signals the car produces and plot them side by side.',
  },
  {
    icon: Flag,
    title: 'Sessions and laps',
    body: 'Every run is saved as a session you can replay, compare, and break down lap by lap.',
  },
  {
    icon: LayoutDashboard,
    title: 'Dashboards',
    body: 'Build the views each subsystem needs, from battery health to suspension travel.',
  },
  {
    icon: Database,
    title: 'Queries and exports',
    body: 'Pull exactly the data you need for analysis and take it into your own tools.',
  },
  {
    icon: Users,
    title: 'Built for the team',
    body: 'One place for drivers, engineers, and leads to look at the same numbers.',
  },
]

function Landing() {
  return (
    <div className="relative min-h-svh overflow-hidden">
      <div
        aria-hidden
        className="pointer-events-none absolute inset-x-0 -top-40 -z-10 mx-auto h-[36rem] max-w-5xl rounded-full bg-linear-to-r from-gr-pink/25 to-gr-purple/25 blur-3xl"
      />

      <header className="mx-auto flex h-16 max-w-6xl items-center justify-between px-4 sm:px-6">
        <a href="/" className="flex items-center gap-2 font-semibold">
          <img src="/mapache.png" alt="" className="h-7 w-auto" />
          Mapache
        </a>
        <nav className="flex items-center gap-1 text-sm">
          <Button asChild variant="ghost" size="sm">
            <a href="#features">Features</a>
          </Button>
          <Button asChild variant="ghost" size="sm">
            <Link to="/dashboard">Dashboard preview</Link>
          </Button>
          <Button asChild variant="ghost" size="sm">
            <a href={GITHUB_URL} target="_blank" rel="noreferrer">
              GitHub <ArrowUpRight />
            </a>
          </Button>
        </nav>
      </header>

      <main>
        <section className="mx-auto grid max-w-6xl items-center gap-12 px-4 pt-16 pb-24 sm:px-6 lg:grid-cols-2 lg:pt-24">
          <div className="space-y-6">
            <span className="inline-flex items-center rounded-full border px-3 py-1 text-xs text-muted-foreground">
              v4 · early alpha
            </span>
            <h1 className="text-4xl font-semibold tracking-tight text-balance sm:text-6xl">
              Every signal from the car, <span className="text-brand">in one place</span>
            </h1>
            <p className="max-w-xl text-lg text-pretty text-muted-foreground">
              Mapache is Gaucho Racing&apos;s telemetry and data analytics platform. Stream live data from the car, dig
              into past runs, and share what you find with the rest of the team.
            </p>
            <div className="flex flex-wrap gap-3">
              <Button
                asChild
                size="lg"
                className="bg-linear-to-r from-gr-pink to-gr-purple text-white hover:opacity-90"
              >
                <a href="#features">See what it does</a>
              </Button>
              <Button asChild size="lg" variant="outline">
                <a href={GITHUB_URL} target="_blank" rel="noreferrer">
                  View on GitHub <ArrowUpRight />
                </a>
              </Button>
            </div>
          </div>
          <TelemetryPreview />
        </section>

        <section id="features" className="mx-auto max-w-6xl scroll-mt-8 px-4 py-24 sm:px-6">
          <div className="mb-12 max-w-2xl space-y-3">
            <h2 className="text-3xl font-semibold tracking-tight">From the track to the data</h2>
            <p className="text-muted-foreground">
              Everything the team needs to understand how the car is performing, in one platform.
            </p>
          </div>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {features.map(({ icon: Icon, title, body }) => (
              <div key={title} className="rounded-xl border bg-card/40 p-6 transition-colors hover:bg-card">
                <Icon className="mb-4 size-6 text-gr-pink" />
                <h3 className="mb-2 font-medium">{title}</h3>
                <p className="text-sm text-muted-foreground">{body}</p>
              </div>
            ))}
          </div>
        </section>

        <section className="mx-auto max-w-6xl px-4 pb-24 sm:px-6">
          <div className="flex flex-col items-center gap-8 rounded-2xl border bg-card/40 p-10 text-center sm:flex-row sm:text-left">
            <img src="/gr-logo.png" alt="Gaucho Racing" className="size-28 shrink-0" />
            <div className="space-y-2">
              <h2 className="text-2xl font-semibold tracking-tight">Built by Gaucho Racing</h2>
              <p className="text-muted-foreground">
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

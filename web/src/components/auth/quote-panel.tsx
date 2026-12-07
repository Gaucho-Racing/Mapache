import { useEffect, useState } from 'react'
import { QUOTES } from '@/components/auth/quotes'

const ROTATE_MS = 8000

export function QuotePanel() {
  const [index, setIndex] = useState(() => Math.floor(Math.random() * QUOTES.length))

  useEffect(() => {
    const id = setInterval(() => setIndex((i) => (i + 1) % QUOTES.length), ROTATE_MS)
    return () => clearInterval(id)
  }, [])

  const { quote, author } = QUOTES[index]

  return (
    <figure className="relative overflow-hidden rounded-xl border bg-background/80 px-5 py-4">
      <div key={index} className="animate-in space-y-2 duration-500 fade-in slide-in-from-bottom-1">
        <blockquote className="text-[15px] leading-relaxed whitespace-pre-line">&ldquo;{quote}&rdquo;</blockquote>
        <figcaption className="text-sm text-muted-foreground">{author}</figcaption>
      </div>
      <div className="absolute inset-x-0 bottom-0 h-0.5 bg-border">
        <div
          key={index}
          className="h-full origin-left animate-[quote-progress_linear_forwards] bg-hud/70"
          style={{ animationDuration: `${ROTATE_MS}ms` }}
        />
      </div>
    </figure>
  )
}

import { useEffect, useState } from 'react'
import { QUOTES } from '@/components/auth/quotes'
import { cn } from '@/lib/utils'

const SHOW_MS = 8000
const EXIT_MS = 400

export function QuotePanel() {
  const [index, setIndex] = useState(() => Math.floor(Math.random() * QUOTES.length))
  const [leaving, setLeaving] = useState(false)

  useEffect(() => {
    if (leaving) {
      const id = setTimeout(() => {
        setIndex((i) => (i + 1) % QUOTES.length)
        setLeaving(false)
      }, EXIT_MS)
      return () => clearTimeout(id)
    }
    const id = setTimeout(() => setLeaving(true), SHOW_MS)
    return () => clearTimeout(id)
  }, [leaving])

  const { quote, author } = QUOTES[index]

  return (
    <figure className="overflow-hidden rounded-xl border bg-background/80 px-5 py-4">
      <div
        key={index}
        className={cn(
          'space-y-2 fill-mode-forwards',
          leaving
            ? 'animate-out duration-400 ease-in fade-out slide-out-to-top-4'
            : 'animate-in duration-500 ease-out fade-in slide-in-from-bottom-4',
        )}
      >
        <blockquote className="text-[15px] leading-relaxed whitespace-pre-line">&ldquo;{quote}&rdquo;</blockquote>
        <figcaption className="text-sm text-muted-foreground">{author}</figcaption>
      </div>
    </figure>
  )
}

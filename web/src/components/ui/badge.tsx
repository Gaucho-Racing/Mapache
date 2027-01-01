import { cva, type VariantProps } from 'class-variance-authority'
import type { ComponentProps } from 'react'
import { cn } from '@/lib/utils'

const badgeVariants = cva(
  'inline-flex w-fit shrink-0 items-center gap-1.5 rounded-md px-1.5 py-0.5 text-xs font-medium whitespace-nowrap [&>svg]:size-3',
  {
    variants: {
      variant: {
        default: 'bg-muted text-foreground',
        outline: 'border text-muted-foreground',
        live: 'bg-status-good/12 text-status-good',
        debug: 'bg-debug/12 text-debug ring-1 ring-debug/40 ring-inset dark:bg-debug/10',
        beta: 'bg-gr-purple/12 text-gr-purple ring-1 ring-gr-purple/30 ring-inset dark:bg-gr-purple/25 dark:text-[#c9a3ff] dark:ring-gr-purple/50',
      },
    },
    defaultVariants: { variant: 'default' },
  },
)

function Badge({ className, variant, ...props }: ComponentProps<'span'> & VariantProps<typeof badgeVariants>) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />
}

export { Badge }

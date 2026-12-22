import { Check, ChevronDown } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'

// With a label the menu offers "All" (null); without one a value is required.
export function FilterMenu<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label?: string
  value: T | null
  options: { value: T; label: string }[]
  onChange: (value: T | null) => void
}) {
  const current = options.find((o) => o.value === value)
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm">
          {label && <span className={current ? 'text-muted-foreground' : undefined}>{label}</span>}
          {current && <span>{current.label}</span>}
          <ChevronDown className="text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-48">
        {label && (
          <DropdownMenuItem onSelect={() => onChange(null)}>
            <span className="flex-1">All</span>
            {value === null && <Check className="stroke-3" />}
          </DropdownMenuItem>
        )}
        {options.map((o) => (
          <DropdownMenuItem key={o.value} onSelect={() => onChange(o.value)}>
            <span className="flex-1">{o.label}</span>
            {o.value === value && <Check className="stroke-3" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

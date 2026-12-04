import { Check, Palette } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { fonts, useDesign, type Corners } from '@/lib/design'

const cornerOptions: { value: Corners; label: string }[] = [
  { value: 'square', label: 'Square' },
  { value: 'rounded', label: 'Rounded' },
]

export function DesignMenu() {
  const { corners, font, setCorners, setFont } = useDesign()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" aria-label="Design options">
          <Palette />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-60">
        <DropdownMenuLabel className="text-xs text-muted-foreground">Corners</DropdownMenuLabel>
        {cornerOptions.map((option) => (
          <DropdownMenuItem key={option.value} onSelect={(e) => (e.preventDefault(), setCorners(option.value))}>
            <span className="flex-1">{option.label}</span>
            {corners === option.value && <Check className="stroke-3" />}
          </DropdownMenuItem>
        ))}
        <DropdownMenuSeparator />
        <DropdownMenuLabel className="text-xs text-muted-foreground">Font</DropdownMenuLabel>
        {fonts.map((option) => (
          <DropdownMenuItem key={option.value} onSelect={(e) => (e.preventDefault(), setFont(option.value))}>
            <span className="flex-1" style={{ fontFamily: `var(--font-preview-${option.value})` }}>
              {option.label}
            </span>
            <span className="text-xs text-muted-foreground">{option.mono}</span>
            {font === option.value && <Check className="stroke-3" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

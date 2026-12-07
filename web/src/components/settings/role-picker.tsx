import { ChevronDown } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { roleSummary, type Role } from '@/lib/core'

type RolePickerProps = {
  roles: Role[]
  value: string[]
  onChange: (ids: string[]) => void
  canGrant: (role: Role) => boolean
  disabled?: boolean
  variant?: 'ghost' | 'outline'
}

export function RolePicker({ roles, value, onChange, canGrant, disabled, variant = 'ghost' }: RolePickerProps) {
  const selected = roles.filter((r) => value.includes(r.id))
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild disabled={disabled}>
        <Button variant={variant} size="sm" className="max-w-56 justify-between font-normal">
          <span className="truncate">{roleSummary(selected)}</span>
          <ChevronDown className="text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-64">
        <DropdownMenuLabel className="text-xs text-muted-foreground">Roles</DropdownMenuLabel>
        {roles.map((role) => (
          <DropdownMenuCheckboxItem
            key={role.id}
            checked={value.includes(role.id)}
            disabled={!canGrant(role)}
            onSelect={(event) => event.preventDefault()}
            onCheckedChange={(checked) =>
              onChange(checked ? [...value, role.id] : value.filter((id) => id !== role.id))
            }
          >
            <div className="flex min-w-0 flex-col">
              <span>{role.name}</span>
              {role.description && <span className="truncate text-xs text-muted-foreground">{role.description}</span>}
            </div>
          </DropdownMenuCheckboxItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

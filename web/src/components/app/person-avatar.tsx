import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { displayName, initials } from '@/lib/core'
import { cn } from '@/lib/utils'

type Person = { first_name: string | null; last_name: string | null; email?: string; avatar_url: string | null }

export function PersonAvatar({ person, className }: { person: Person; className?: string }) {
  return (
    <Avatar className={cn('size-8 rounded-lg', className)}>
      {person.avatar_url && <AvatarImage src={person.avatar_url} alt="" />}
      <AvatarFallback className="rounded-lg text-xs">{initials(displayName(person))}</AvatarFallback>
    </Avatar>
  )
}

export function OrgMark({ name, logoURL, className }: { name: string; logoURL?: string | null; className?: string }) {
  if (logoURL) {
    return <img src={logoURL} alt="" className={cn('size-6 shrink-0 rounded-md border object-cover', className)} />
  }
  return (
    <span
      className={cn(
        'flex size-6 shrink-0 items-center justify-center rounded-md border bg-panel-raised text-[10px] font-semibold',
        className,
      )}
    >
      {initials(name)}
    </span>
  )
}

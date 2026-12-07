import { passwordStrength } from '@/lib/password'
import { cn } from '@/lib/utils'

const fill = ['bg-status-critical', 'bg-status-warning', 'bg-status-good', 'bg-status-good']
const text = ['text-status-critical', 'text-status-warning', 'text-status-good', 'text-status-good']

export function PasswordStrength({ password }: { password: string }) {
  const { score, label } = passwordStrength(password)
  const empty = password.length === 0

  return (
    <div className="flex items-center gap-3">
      <div className="grid flex-1 grid-cols-4 gap-1">
        {[1, 2, 3, 4].map((segment) => (
          <span
            key={segment}
            className={cn(
              'h-1 rounded-full bg-muted transition-colors duration-300',
              !empty && segment <= score && fill[score - 1],
            )}
          />
        ))}
      </div>
      <span
        className={cn(
          'w-20 text-right text-xs font-medium transition-colors',
          empty ? 'text-muted-foreground' : text[score - 1],
        )}
      >
        {empty ? 'At least 8' : label}
      </span>
    </div>
  )
}

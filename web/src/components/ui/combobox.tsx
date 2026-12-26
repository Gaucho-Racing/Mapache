import * as React from 'react'
import { cn } from 'cn'
import { CheckIcon, ChevronDownIcon } from 'lucide-react'
import { Popover as PopoverPrimitive } from 'radix-ui'
import { Input } from '@/components/ui/input'

type ComboboxProps = Omit<React.ComponentProps<'input'>, 'value' | 'onChange' | 'list'> & {
  value: string
  onValueChange: (value: string) => void
  options: string[]
  optionClassName?: string
}

function Combobox({ value, onValueChange, options, optionClassName, className, disabled, ...props }: ComboboxProps) {
  const listId = React.useId()
  const inputRef = React.useRef<HTMLInputElement>(null)
  const listRef = React.useRef<HTMLDivElement>(null)
  const [open, setOpen] = React.useState(false)
  const [filtering, setFiltering] = React.useState(false)
  const [active, setActive] = React.useState(-1)

  const query = value.trim().toLowerCase()
  const visible = filtering && query ? options.filter((o) => o.toLowerCase().includes(query)) : options
  const shown = open && visible.length > 0

  React.useEffect(() => {
    if (active >= 0) listRef.current?.children[active]?.scrollIntoView({ block: 'nearest' })
  }, [active])

  function show() {
    setFiltering(false)
    setActive(options.indexOf(value))
    setOpen(true)
  }

  function choose(option: string) {
    onValueChange(option)
    setOpen(false)
    setActive(-1)
  }

  function onKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      if (!shown) return show()
      const step = event.key === 'ArrowDown' ? 1 : -1
      setActive((i) => (i + step + visible.length) % visible.length)
    } else if (event.key === 'Enter' && shown && active >= 0 && active < visible.length) {
      event.preventDefault()
      choose(visible[active])
    } else if (event.key === 'Escape' && shown) {
      event.preventDefault()
      event.stopPropagation()
      setOpen(false)
    }
  }

  return (
    <PopoverPrimitive.Root open={shown} onOpenChange={setOpen}>
      <PopoverPrimitive.Anchor asChild>
        <div className="relative">
          <Input
            ref={inputRef}
            role="combobox"
            aria-expanded={shown}
            aria-controls={listId}
            aria-autocomplete="list"
            aria-activedescendant={shown && active >= 0 ? `${listId}-${active}` : undefined}
            autoComplete="off"
            spellCheck={false}
            value={value}
            disabled={disabled}
            onChange={(event) => {
              onValueChange(event.target.value)
              setFiltering(true)
              setActive(-1)
              setOpen(true)
            }}
            onClick={() => !shown && show()}
            onKeyDown={onKeyDown}
            onBlur={() => setOpen(false)}
            className={cn('pr-9', className)}
            {...props}
          />
          <button
            type="button"
            tabIndex={-1}
            aria-label="Show suggestions"
            disabled={disabled || options.length === 0}
            onMouseDown={(event) => event.preventDefault()}
            onClick={() => {
              inputRef.current?.focus()
              if (shown) setOpen(false)
              else show()
            }}
            className="absolute inset-y-0 right-0 flex w-9 items-center justify-center text-muted-foreground hover:text-foreground disabled:pointer-events-none disabled:opacity-50"
          >
            <ChevronDownIcon className={cn('size-4 transition-transform', shown && 'rotate-180')} />
          </button>
        </div>
      </PopoverPrimitive.Anchor>
      <PopoverPrimitive.Portal>
        <PopoverPrimitive.Content
          align="start"
          sideOffset={4}
          onOpenAutoFocus={(event) => event.preventDefault()}
          onCloseAutoFocus={(event) => event.preventDefault()}
          onInteractOutside={(event) => {
            if (inputRef.current?.parentElement?.contains(event.target as Node)) event.preventDefault()
          }}
          className="z-50 w-(--radix-popover-trigger-width) rounded-md border bg-popover p-1 text-popover-foreground shadow-md data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0"
        >
          <div ref={listRef} id={listId} role="listbox" className="max-h-64 overflow-y-auto">
            {visible.map((option, i) => (
              <div
                key={option}
                id={`${listId}-${i}`}
                role="option"
                aria-selected={option === value}
                data-active={i === active || undefined}
                onMouseDown={(event) => event.preventDefault()}
                onMouseMove={() => setActive(i)}
                onClick={() => choose(option)}
                className={cn(
                  'flex cursor-default items-center gap-2 rounded-sm px-2 py-1.5 text-sm select-none data-[active]:bg-accent data-[active]:text-accent-foreground',
                  optionClassName,
                )}
              >
                <span className="min-w-0 flex-1 truncate">{option}</span>
                {option === value && <CheckIcon className="size-4 shrink-0 text-hud" />}
              </div>
            ))}
          </div>
        </PopoverPrimitive.Content>
      </PopoverPrimitive.Portal>
    </PopoverPrimitive.Root>
  )
}

export { Combobox }

import { ImageUp } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import Cropper, { type Area, type Point } from 'react-easy-crop'
import { FormError } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

const OUTPUT_SIZE = 512
const ACCEPTED_TYPES = ['image/png', 'image/jpeg', 'image/webp']
const MAX_SOURCE_BYTES = 20 * 1024 * 1024

export function ImageUploadButton({
  label,
  title,
  description,
  round = false,
  disabled,
  onUpload,
}: {
  label: string
  title: string
  description: string
  round?: boolean
  disabled?: boolean
  onUpload: (image: Blob) => Promise<unknown>
}) {
  const input = useRef<HTMLInputElement>(null)
  const [source, setSource] = useState<string | null>(null)
  const [pickError, setPickError] = useState<string | null>(null)

  useEffect(() => () => void (source && URL.revokeObjectURL(source)), [source])

  return (
    <>
      <input
        ref={input}
        type="file"
        accept={ACCEPTED_TYPES.join(',')}
        className="hidden"
        onChange={(event) => {
          const file = event.target.files?.[0]
          event.target.value = ''
          if (!file) return
          if (!ACCEPTED_TYPES.includes(file.type)) {
            setPickError('Choose a PNG, JPEG, or WebP image.')
            return
          }
          if (file.size > MAX_SOURCE_BYTES) {
            setPickError('Choose an image under 20 MB.')
            return
          }
          setPickError(null)
          setSource(URL.createObjectURL(file))
        }}
      />
      <Button type="button" size="sm" variant="outline" disabled={disabled} onClick={() => input.current?.click()}>
        <ImageUp /> {label}
      </Button>
      {pickError && (
        <p role="alert" className="text-xs text-status-critical">
          {pickError}
        </p>
      )}
      <ImageCropDialog
        source={source}
        title={title}
        description={description}
        round={round}
        onClose={() => setSource(null)}
        onUpload={onUpload}
      />
    </>
  )
}

function ImageCropDialog({
  source,
  title,
  description,
  round,
  onClose,
  onUpload,
}: {
  source: string | null
  title: string
  description: string
  round: boolean
  onClose: () => void
  onUpload: (image: Blob) => Promise<unknown>
}) {
  const [crop, setCrop] = useState<Point>({ x: 0, y: 0 })
  const [zoom, setZoom] = useState(1)
  const [area, setArea] = useState<Area | null>(null)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const onCropComplete = useCallback((_: Area, pixels: Area) => setArea(pixels), [])

  const close = () => {
    if (pending) return
    setCrop({ x: 0, y: 0 })
    setZoom(1)
    setArea(null)
    setError(null)
    onClose()
  }

  const save = async () => {
    if (!source || !area) return
    setPending(true)
    setError(null)
    try {
      await onUpload(await cropToSquare(source, area))
      setPending(false)
      close()
    } catch (err) {
      setPending(false)
      setError(err)
    }
  }

  return (
    <Dialog open={source !== null} onOpenChange={(open) => !open && close()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <div className="relative aspect-square w-full overflow-hidden rounded-lg border bg-panel-raised">
          {source && (
            <Cropper
              image={source}
              crop={crop}
              zoom={zoom}
              maxZoom={4}
              aspect={1}
              objectFit="cover"
              cropShape={round ? 'round' : 'rect'}
              showGrid={false}
              onCropChange={setCrop}
              onZoomChange={setZoom}
              onCropComplete={onCropComplete}
            />
          )}
        </div>
        <label className="flex items-center gap-3 text-sm text-muted-foreground">
          Zoom
          <input
            type="range"
            min={1}
            max={4}
            step={0.01}
            value={zoom}
            onChange={(event) => setZoom(Number(event.target.value))}
            className="flex-1 accent-hud"
          />
        </label>
        <FormError error={error} />
        <DialogFooter>
          <Button variant="outline" onClick={close} disabled={pending}>
            Cancel
          </Button>
          <Button onClick={() => void save()} disabled={!area || pending}>
            {pending ? 'Uploading…' : 'Save'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

async function cropToSquare(source: string, area: Area): Promise<Blob> {
  const image = await loadImage(source)
  const canvas = document.createElement('canvas')
  canvas.width = OUTPUT_SIZE
  canvas.height = OUTPUT_SIZE
  const context = canvas.getContext('2d')
  if (!context) throw new Error('Your browser could not prepare the image.')
  context.imageSmoothingQuality = 'high'
  context.drawImage(image, area.x, area.y, area.width, area.height, 0, 0, OUTPUT_SIZE, OUTPUT_SIZE)
  // Browsers that cannot encode WebP fall back to PNG, which the server also accepts.
  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/webp', 0.9))
  if (!blob) throw new Error('Your browser could not prepare the image.')
  return blob
}

function loadImage(source: string) {
  return new Promise<HTMLImageElement>((resolve, reject) => {
    const image = new Image()
    image.addEventListener('load', () => resolve(image))
    image.addEventListener('error', () => reject(new Error('That image could not be opened.')))
    image.src = source
  })
}

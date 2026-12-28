import { useCallback, useEffect, useRef, useState } from 'react'
import { t } from '../../lib/i18n'

const CROP_VIEWPORT_SIZE = 280
const OUTPUT_SIZE = 256
const MIN_ZOOM = 1
const MAX_ZOOM = 4
const WEBP_QUALITY = 0.85

interface AvatarCropModalProps {
  imageSrc: string
  onCancel: () => void
  onConfirm: (blob: Blob) => Promise<void>
}

interface Offset {
  x: number
  y: number
}

interface NaturalSize {
  width: number
  height: number
}

function clampOffset(
  offset: Offset,
  size: NaturalSize,
  zoom: number,
  viewport: number,
): Offset {
  const baseScale = Math.max(viewport / size.width, viewport / size.height)
  const scaledW = size.width * baseScale * zoom
  const scaledH = size.height * baseScale * zoom
  const maxX = Math.max(0, (scaledW - viewport) / 2)
  const maxY = Math.max(0, (scaledH - viewport) / 2)
  return {
    x: Math.min(maxX, Math.max(-maxX, offset.x)),
    y: Math.min(maxY, Math.max(-maxY, offset.y)),
  }
}

export function AvatarCropModal({
  imageSrc,
  onCancel,
  onConfirm,
}: AvatarCropModalProps) {
  const imgRef = useRef<HTMLImageElement | null>(null)
  const dragRef = useRef<{
    pointerId: number
    startX: number
    startY: number
    originX: number
    originY: number
  } | null>(null)

  const [naturalSize, setNaturalSize] = useState<NaturalSize | null>(null)
  const [zoom, setZoom] = useState(1)
  const [offset, setOffset] = useState<Offset>({ x: 0, y: 0 })
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !submitting) {
        onCancel()
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [onCancel, submitting])

  const handleImageLoad = (e: React.SyntheticEvent<HTMLImageElement>) => {
    const img = e.currentTarget
    setNaturalSize({
      width: img.naturalWidth,
      height: img.naturalHeight,
    })
    setZoom(1)
    setOffset({ x: 0, y: 0 })
    setError(null)
  }

  const updateZoom = useCallback(
    (nextZoom: number) => {
      const clampedZoom = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, nextZoom))
      setZoom(clampedZoom)
      if (naturalSize) {
        setOffset((prev) =>
          clampOffset(prev, naturalSize, clampedZoom, CROP_VIEWPORT_SIZE),
        )
      }
    },
    [naturalSize],
  )

  const handlePointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!naturalSize) return
    e.currentTarget.setPointerCapture(e.pointerId)
    dragRef.current = {
      pointerId: e.pointerId,
      startX: e.clientX,
      startY: e.clientY,
      originX: offset.x,
      originY: offset.y,
    }
  }

  const handlePointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current
    if (!drag || drag.pointerId !== e.pointerId || !naturalSize) return
    const nextOffset = {
      x: drag.originX + (e.clientX - drag.startX),
      y: drag.originY + (e.clientY - drag.startY),
    }
    setOffset(clampOffset(nextOffset, naturalSize, zoom, CROP_VIEWPORT_SIZE))
  }

  const handlePointerUp = (e: React.PointerEvent<HTMLDivElement>) => {
    if (dragRef.current?.pointerId === e.pointerId) {
      dragRef.current = null
      if (e.currentTarget.hasPointerCapture(e.pointerId)) {
        e.currentTarget.releasePointerCapture(e.pointerId)
      }
    }
  }

  const handleWheel = (e: React.WheelEvent<HTMLDivElement>) => {
    if (!naturalSize) return
    e.preventDefault()
    const delta = -e.deltaY * 0.0025
    updateZoom(zoom + delta)
  }

  const handleApply = async () => {
    const img = imgRef.current
    if (!img || !naturalSize) return

    setSubmitting(true)
    setError(null)
    try {
      const canvas = document.createElement('canvas')
      canvas.width = OUTPUT_SIZE
      canvas.height = OUTPUT_SIZE
      const ctx = canvas.getContext('2d')
      if (!ctx) {
        throw new Error(t('profile.cropError'))
      }

      const baseScale = Math.max(
        CROP_VIEWPORT_SIZE / naturalSize.width,
        CROP_VIEWPORT_SIZE / naturalSize.height,
      )
      const totalScale = baseScale * zoom
      const ratio = OUTPUT_SIZE / CROP_VIEWPORT_SIZE

      const drawW = naturalSize.width * totalScale * ratio
      const drawH = naturalSize.height * totalScale * ratio
      const drawX = OUTPUT_SIZE / 2 + offset.x * ratio - drawW / 2
      const drawY = OUTPUT_SIZE / 2 + offset.y * ratio - drawH / 2

      ctx.imageSmoothingEnabled = true
      ctx.imageSmoothingQuality = 'high'
      ctx.drawImage(img, drawX, drawY, drawW, drawH)

      const blob = await new Promise<Blob | null>((resolve) =>
        canvas.toBlob(resolve, 'image/webp', WEBP_QUALITY),
      )
      if (!blob || blob.type !== 'image/webp') {
        throw new Error(t('profile.webpUnsupported'))
      }

      await onConfirm(blob)
    } catch (err) {
      setError(err instanceof Error ? err.message : t('profile.cropError'))
      setSubmitting(false)
    }
  }

  const baseScale = naturalSize
    ? Math.max(
        CROP_VIEWPORT_SIZE / naturalSize.width,
        CROP_VIEWPORT_SIZE / naturalSize.height,
      )
    : 1
  const renderedW = naturalSize ? naturalSize.width * baseScale * zoom : 0
  const renderedH = naturalSize ? naturalSize.height * baseScale * zoom : 0

  return (
    <div
      className="avatar-crop-backdrop"
      role="dialog"
      aria-modal="true"
      aria-labelledby="avatar-crop-title"
      onClick={() => {
        if (!submitting) onCancel()
      }}
    >
      <div
        className="avatar-crop-modal"
        onClick={(e) => e.stopPropagation()}
      >
        <header className="avatar-crop-modal__header">
          <h2 id="avatar-crop-title">{t('profile.cropTitle')}</h2>
          <p>{t('profile.cropHint')}</p>
        </header>

        <div
          className="avatar-crop-stage"
          style={{ width: CROP_VIEWPORT_SIZE, height: CROP_VIEWPORT_SIZE }}
          onPointerDown={handlePointerDown}
          onPointerMove={handlePointerMove}
          onPointerUp={handlePointerUp}
          onPointerCancel={handlePointerUp}
          onWheel={handleWheel}
        >
          <img
            ref={imgRef}
            src={imageSrc}
            alt=""
            draggable={false}
            onLoad={handleImageLoad}
            className="avatar-crop-stage__img"
            style={
              naturalSize
                ? {
                    width: renderedW,
                    height: renderedH,
                    transform: `translate(-50%, -50%) translate(${offset.x}px, ${offset.y}px)`,
                  }
                : { opacity: 0 }
            }
          />
          <div className="avatar-crop-stage__mask" aria-hidden="true" />
        </div>

        <label className="avatar-crop-zoom">
          <span>{t('profile.cropZoom')}</span>
          <input
            type="range"
            min={MIN_ZOOM}
            max={MAX_ZOOM}
            step={0.01}
            value={zoom}
            onChange={(e) => updateZoom(Number(e.target.value))}
            disabled={!naturalSize || submitting}
          />
          <span className="avatar-crop-zoom__value">
            {Math.round(zoom * 100)}%
          </span>
        </label>

        {error ? (
          <p className="form-feedback form-feedback--error" role="alert">
            {error}
          </p>
        ) : null}

        <div className="avatar-crop-modal__actions">
          <button
            type="button"
            className="button button--ghost"
            onClick={onCancel}
            disabled={submitting}
          >
            {t('auth.cancel')}
          </button>
          <button
            type="button"
            className="button button--primary"
            onClick={() => void handleApply()}
            disabled={!naturalSize || submitting}
          >
            {submitting ? t('profile.uploadingAvatar') : t('profile.cropApply')}
          </button>
        </div>
      </div>
    </div>
  )
}

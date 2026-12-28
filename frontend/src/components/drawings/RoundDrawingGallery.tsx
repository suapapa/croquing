import { useEffect, useState } from 'react'
import { deleteDrawing, resolveMediaUrl } from '../../api/drawingApi'
import { useAuth } from '../../contexts/authContextValue'
import { t } from '../../lib/i18n'
import type { Drawing, RoundReference } from '../../types/drawing'
import { EmojiReactionBar } from './EmojiReactionBar'

interface RoundDrawingGalleryProps {
  roundNumber: number
  drawings: Drawing[]
  reference?: RoundReference
  onReactionUpdated: (
    drawingId: string,
    counts: Record<string, number>,
    myReactions: string[],
  ) => void
  onDeleted: (drawingId: string) => void
}

export function RoundDrawingGallery({
  roundNumber,
  drawings,
  reference,
  onReactionUpdated,
  onDeleted,
}: RoundDrawingGalleryProps) {
  const { user } = useAuth()
  const [lightboxId, setLightboxId] = useState<string | null>(null)
  const [compareRef, setCompareRef] = useState(false)
  const [deletingId, setDeletingId] = useState<string | null>(null)

  const activeDrawing = lightboxId
    ? drawings.find((d) => d.id === lightboxId) ?? null
    : null

  useEffect(() => {
    if (!activeDrawing) return
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setLightboxId(null)
      }
    }
    document.addEventListener('keydown', handleKey)
    return () => document.removeEventListener('keydown', handleKey)
  }, [activeDrawing])

  async function handleDelete(drawingId: string) {
    if (!window.confirm(t('myDrawings.confirmDelete'))) return
    setDeletingId(drawingId)
    try {
      await deleteDrawing(drawingId)
      if (lightboxId === drawingId) {
        setLightboxId(null)
      }
      onDeleted(drawingId)
    } finally {
      setDeletingId(null)
    }
  }

  return (
    <section
      className="round-gallery"
      aria-label={t('drawing.galleryTitle', {
        round: roundNumber,
        count: drawings.length,
      })}
    >
      <div className="round-gallery__header">
        <h3>
          {t('drawing.galleryTitle', {
            round: roundNumber,
            count: drawings.length,
          })}
        </h3>
      </div>

      {drawings.length === 0 ? (
        <p className="round-gallery__empty">{t('drawing.galleryEmpty')}</p>
      ) : (
        <div className="round-gallery__grid">
          {drawings.map((d) => {
            const canDelete = Boolean(
              user &&
                user.status === 'active' &&
                (user.id === d.user_id || user.role === 'admin'),
            )
            const initial = (d.author.nickname.trim()[0] || '?').toUpperCase()

            return (
              <article key={d.id} className="sketch-card">
                <button
                  type="button"
                  className="sketch-card__media-btn"
                  onClick={() => {
                    setLightboxId(d.id)
                    setCompareRef(false)
                  }}
                >
                  <img
                    src={resolveMediaUrl(d.thumb_url)}
                    alt={
                      d.caption ||
                      t('drawing.byAuthor', { name: d.author.nickname })
                    }
                    loading="lazy"
                  />
                </button>

                <div className="sketch-card__body">
                  <div className="sketch-card__author-row">
                    <div className="sketch-card__author">
                      {d.author.avatar_url ? (
                        <img
                          src={resolveMediaUrl(d.author.avatar_url)}
                          alt=""
                          className="user-menu__avatar"
                        />
                      ) : (
                        <span className="user-menu__avatar user-menu__avatar--fallback">
                          {initial}
                        </span>
                      )}
                      <span>{d.author.nickname}</span>
                    </div>
                    {canDelete ? (
                      <button
                        type="button"
                        className="button button--ghost button--danger-text sketch-card__delete"
                        disabled={deletingId === d.id}
                        onClick={() => void handleDelete(d.id)}
                      >
                        {t('drawing.deleteAction')}
                      </button>
                    ) : null}
                  </div>

                  {d.caption ? (
                    <p className="sketch-card__caption">{d.caption}</p>
                  ) : null}

                  <EmojiReactionBar
                    drawing={d}
                    onUpdated={onReactionUpdated}
                  />
                </div>
              </article>
            )
          })}
        </div>
      )}

      {activeDrawing ? (
        <div
          className="lightbox"
          role="dialog"
          aria-modal="true"
          aria-label={activeDrawing.author.nickname}
          onClick={(e) => {
            if (e.target === e.currentTarget) {
              setLightboxId(null)
            }
          }}
        >
          <div className="lightbox__panel">
            <header className="lightbox__header">
              <div className="lightbox__author">
                <strong>{activeDrawing.author.nickname}</strong>
                {activeDrawing.caption ? (
                  <span> — {activeDrawing.caption}</span>
                ) : null}
              </div>
              <div className="lightbox__actions">
                {reference ? (
                  <button
                    type="button"
                    className="button button--secondary"
                    onClick={() => setCompareRef((prev) => !prev)}
                  >
                    {compareRef
                      ? t('drawing.hideRef')
                      : t('drawing.compareRef')}
                  </button>
                ) : null}
                <button
                  type="button"
                  className="button button--ghost"
                  onClick={() => setLightboxId(null)}
                  aria-label={t('drawing.closeLightbox')}
                >
                  ✕
                </button>
              </div>
            </header>

            <div
              className={`lightbox__stage${
                compareRef && reference ? ' lightbox__stage--split' : ''
              }`}
            >
              <figure className="lightbox__figure">
                <img
                  src={resolveMediaUrl(activeDrawing.image_url)}
                  alt={activeDrawing.caption || activeDrawing.author.nickname}
                />
              </figure>
              {compareRef && reference ? (
                <figure className="lightbox__figure">
                  <img
                    src={reference.large_image_url}
                    alt={t('drawing.referencePhoto')}
                  />
                  <figcaption>
                    {t('drawing.referencePhoto')}
                    {reference.photographer
                      ? ` · ${reference.photographer}`
                      : ''}
                  </figcaption>
                </figure>
              ) : null}
            </div>

            <footer className="lightbox__footer">
              <EmojiReactionBar
                drawing={activeDrawing}
                onUpdated={onReactionUpdated}
              />
            </footer>
          </div>
        </div>
      ) : null}
    </section>
  )
}

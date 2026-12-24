import { useCallback, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { getLobbyGallery } from '../api/drawingApi'
import { DrawingUploadBox } from '../components/drawings/DrawingUploadBox'
import { RoundDrawingGallery } from '../components/drawings/RoundDrawingGallery'
import { PageHeader } from '../components/layout/PageHeader'
import { useAuth } from '../contexts/authContextValue'
import { t } from '../lib/i18n'
import type { Drawing, GalleryResponse } from '../types/drawing'

export function SessionGalleryPage() {
  const { id } = useParams<{ id: string }>()
  const { user } = useAuth()
  const [gallery, setGallery] = useState<GalleryResponse | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!id) return
    let cancelled = false
    getLobbyGallery(id)
      .then((res) => {
        if (!cancelled) {
          setGallery(res)
          setError(null)
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : 'Failed to load gallery')
        }
      })
    return () => {
      cancelled = true
    }
  }, [id])

  const handleUploaded = useCallback((uploaded: Drawing) => {
    setGallery((prev) => {
      if (!prev) return prev
      return {
        ...prev,
        rounds: prev.rounds.map((r) => {
          if (r.round_number !== uploaded.round_number) return r
          const filtered = r.drawings.filter(
            (d) => d.user_id !== uploaded.user_id && d.id !== uploaded.id,
          )
          return { ...r, drawings: [...filtered, uploaded] }
        }),
      }
    })
  }, [])

  const handleReactionUpdated = useCallback(
    (
      drawingId: string,
      counts: Record<string, number>,
      myReactions: string[],
    ) => {
      setGallery((prev) => {
        if (!prev) return prev
        return {
          ...prev,
          rounds: prev.rounds.map((r) => ({
            ...r,
            drawings: r.drawings.map((d) =>
              d.id === drawingId
                ? { ...d, reactions: counts, my_reactions: myReactions }
                : d,
            ),
          })),
        }
      })
    },
    [],
  )

  const handleDeleted = useCallback((drawingId: string) => {
    setGallery((prev) => {
      if (!prev) return prev
      return {
        ...prev,
        rounds: prev.rounds.map((r) => ({
          ...r,
          drawings: r.drawings.filter((d) => d.id !== drawingId),
        })),
      }
    })
  }, [])

  return (
    <main className="subpage">
      <PageHeader />
      <div className="subpage__container">
        <header className="subpage__intro gallery-page__header">
          <div>
            <h1>{t('gallery.pageTitle')}</h1>
            <p>{t('gallery.pageLead')}</p>
          </div>
          {id ? (
            <div className="gallery-page__actions">
              {gallery?.phase === 'FINISHED' && gallery.rounds.length > 0 ? (
                <a
                  className="button button--primary"
                  href={`/api/lobbies/${encodeURIComponent(id)}/photos/download`}
                  download
                >
                  {t('break.downloadPhotos')}
                </a>
              ) : null}
              <Link to={`/lobby/${id}`} className="button button--secondary">
                {t('gallery.backToLobby')}
              </Link>
            </div>
          ) : null}
        </header>

        {error ? (
          <p className="form-feedback form-feedback--error" role="alert">
            {error}
          </p>
        ) : !gallery ? (
          <p className="subpage__status">{t('admin.loading')}</p>
        ) : gallery.rounds.length === 0 ? (
          <section className="subpage__card">
            <p>{t('gallery.empty')}</p>
          </section>
        ) : (
          <div className="gallery-rounds-list">
            {gallery.rounds.map((round) => {
              const hasMyDrawing = Boolean(
                user && round.drawings.some((d) => d.user_id === user.id),
              )
              return (
                <section
                  key={round.round_number}
                  className="subpage__card gallery-round-section"
                >
                  <div className="gallery-round-section__head">
                    <div>
                      <h2>
                        {t('gallery.roundHeading', {
                          round: round.round_number,
                        })}
                      </h2>
                      <p className="subpage__status">
                        {t('gallery.sketchCount', {
                          count: round.drawings.length,
                        })}
                      </p>
                    </div>
                    {round.reference ? (
                      <a
                        href={round.reference.page_url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="gallery-round-section__ref"
                      >
                        <img
                          src={round.reference.preview_url}
                          alt={t('drawing.referencePhoto')}
                        />
                        <span>{t('drawing.referencePhoto')}</span>
                      </a>
                    ) : null}
                  </div>

                  {gallery.phase === 'FINISHED' && id ? (
                    <DrawingUploadBox
                      lobbyId={id}
                      roundNumber={round.round_number}
                      hasMyDrawing={hasMyDrawing}
                      onUploaded={handleUploaded}
                    />
                  ) : null}

                  <RoundDrawingGallery
                    roundNumber={round.round_number}
                    drawings={round.drawings}
                    reference={round.reference}
                    onReactionUpdated={handleReactionUpdated}
                    onDeleted={handleDeleted}
                  />
                </section>
              )
            })}
          </div>
        )}
      </div>
    </main>
  )
}

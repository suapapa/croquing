import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import {
  deleteDrawing,
  listMyDrawings,
  resolveMediaUrl,
} from '../api/drawingApi'
import { PageHeader } from '../components/layout/PageHeader'
import { useAuth } from '../contexts/authContextValue'
import { t } from '../lib/i18n'
import { EMOJI_PALETTE, type UserDrawingsPage } from '../types/drawing'

export function MyDrawingsPage() {
  const { user, loading: authLoading, oidcEnabled, login } = useAuth()
  const [page, setPage] = useState(1)
  const [data, setData] = useState<UserDrawingsPage | null>(null)
  const [loadedPage, setLoadedPage] = useState<number | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!user) return
    let cancelled = false
    listMyDrawings(page, 18)
      .then((res) => {
        if (!cancelled) {
          setData(res)
          setLoadedPage(page)
          setError(null)
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setLoadedPage(page)
          setError(err instanceof Error ? err.message : 'Failed to load')
        }
      })
    return () => {
      cancelled = true
    }
  }, [user, page])

  const loading = Boolean(user) && loadedPage !== page && !error

  async function handleDelete(drawingId: string) {
    if (!window.confirm(t('myDrawings.confirmDelete'))) return
    try {
      await deleteDrawing(drawingId)
      setData((prev) =>
        prev
          ? {
              ...prev,
              total: Math.max(0, prev.total - 1),
              drawings: prev.drawings.filter((d) => d.id !== drawingId),
            }
          : prev,
      )
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete')
    }
  }

  const totalPages = data ? Math.max(1, Math.ceil(data.total / data.per_page)) : 1

  return (
    <main className="subpage">
      <PageHeader />
      <div className="subpage__container">
        <header className="subpage__intro">
          <h1>{t('myDrawings.title')}</h1>
          <p>{t('myDrawings.lead')}</p>
        </header>

        {authLoading ? (
          <p className="subpage__status">{t('admin.loading')}</p>
        ) : !user ? (
          <section className="subpage__card">
            <p>{t('profile.signInPrompt')}</p>
            {oidcEnabled ? (
              <button
                type="button"
                className="button button--primary"
                onClick={() => login('/me/drawings')}
              >
                {t('auth.signIn')}
              </button>
            ) : null}
          </section>
        ) : loading && !data ? (
          <p className="subpage__status">{t('admin.loading')}</p>
        ) : error ? (
          <p className="form-feedback form-feedback--error" role="alert">
            {error}
          </p>
        ) : !data || data.drawings.length === 0 ? (
          <section className="subpage__card">
            <p>{t('myDrawings.empty')}</p>
          </section>
        ) : (
          <>
            <div className="my-drawings-grid">
              {data.drawings.map((item) => (
                <article key={item.id} className="my-drawing-card">
                  <a
                    href={resolveMediaUrl(item.image_url)}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="my-drawing-card__media"
                  >
                    <img
                      src={resolveMediaUrl(item.thumb_url)}
                      alt={item.caption || t('myDrawings.roundLabel', { round: item.round_number })}
                      loading="lazy"
                    />
                  </a>
                  <div className="my-drawing-card__body">
                    <div className="my-drawing-card__meta">
                      <span className="status-pill">
                        {t('myDrawings.roundLabel', { round: item.round_number })}
                      </span>
                      <time dateTime={item.created_at}>
                        {new Date(item.created_at).toLocaleDateString()}
                      </time>
                    </div>
                    {item.caption ? (
                      <p className="my-drawing-card__caption">{item.caption}</p>
                    ) : null}
                    <div className="my-drawing-card__reactions">
                      {EMOJI_PALETTE.filter(
                        (e) => (item.reactions[e.code] || 0) > 0,
                      ).map((e) => (
                        <span key={e.code} className="emoji-count-chip">
                          {e.symbol} {item.reactions[e.code]}
                        </span>
                      ))}
                    </div>
                    <div className="my-drawing-card__actions">
                      <Link
                        to={`/lobby/${item.lobby_id}/gallery`}
                        className="button button--secondary"
                      >
                        {t('myDrawings.openGallery')}
                      </Link>
                      <button
                        type="button"
                        className="button button--ghost button--danger-text"
                        onClick={() => void handleDelete(item.id)}
                      >
                        {t('myDrawings.delete')}
                      </button>
                    </div>
                  </div>
                </article>
              ))}
            </div>

            {totalPages > 1 ? (
              <nav className="pagination-bar" aria-label="Pagination">
                <button
                  type="button"
                  className="button button--secondary"
                  disabled={page <= 1}
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                >
                  {t('myDrawings.prevPage')}
                </button>
                <span>
                  {page} / {totalPages}
                </span>
                <button
                  type="button"
                  className="button button--secondary"
                  disabled={page >= totalPages}
                  onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                >
                  {t('myDrawings.nextPage')}
                </button>
              </nav>
            ) : null}
          </>
        )}
      </div>
    </main>
  )
}

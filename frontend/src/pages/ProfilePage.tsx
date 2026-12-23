import { useState } from 'react'
import { updateMyProfile } from '../api/authApi'
import { PageHeader } from '../components/layout/PageHeader'
import { useAuth } from '../contexts/authContextValue'
import { t } from '../lib/i18n'

export function ProfilePage() {
  const { user, loading, oidcEnabled, login, setUser } = useAuth()
  const [nickname, setNickname] = useState<string | null>(null)
  const [avatarUrl, setAvatarUrl] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [message, setMessage] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const currentNickname = nickname ?? user?.nickname ?? ''
  const currentAvatarUrl = avatarUrl ?? user?.avatar_url ?? ''

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!user) return
    setSaving(true)
    setMessage(null)
    setError(null)
    try {
      const res = await updateMyProfile({
        nickname: currentNickname.trim(),
        avatar_url: currentAvatarUrl.trim(),
      })
      setUser(res.user)
      setNickname(res.user.nickname)
      setAvatarUrl(res.user.avatar_url)
      setMessage(t('profile.saved'))
    } catch (err) {
      setError(err instanceof Error ? err.message : t('profile.saveFailed'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <main className="subpage">
      <PageHeader />
      <div className="subpage__container subpage__container--narrow">
        <header className="subpage__intro">
          <h1>{t('profile.title')}</h1>
          <p>{t('profile.lead')}</p>
        </header>

        {loading ? (
          <p className="subpage__status">{t('admin.loading')}</p>
        ) : !user ? (
          <section className="subpage__card">
            <p>{t('profile.signInPrompt')}</p>
            {oidcEnabled ? (
              <button
                type="button"
                className="button button--primary"
                onClick={() => login('/profile')}
              >
                {t('auth.signIn')}
              </button>
            ) : null}
          </section>
        ) : (
          <section className="subpage__card">
            <div className="profile-meta">
              <div className="profile-meta__avatar-wrap">
                {currentAvatarUrl ? (
                  <img
                    src={currentAvatarUrl}
                    alt=""
                    className="profile-meta__avatar"
                  />
                ) : (
                  <span className="profile-meta__avatar profile-meta__avatar--fallback">
                    {(currentNickname[0] || '?').toUpperCase()}
                  </span>
                )}
              </div>
              <dl className="profile-meta__list">
                <div>
                  <dt>{t('profile.email')}</dt>
                  <dd>{user.email || '—'}</dd>
                </div>
                <div>
                  <dt>{t('profile.role')}</dt>
                  <dd>
                    <span className="status-pill">{user.role}</span>
                  </dd>
                </div>
                <div>
                  <dt>{t('profile.status')}</dt>
                  <dd>
                    <span
                      className={`status-pill status-pill--${user.status}`}
                    >
                      {user.status}
                    </span>
                  </dd>
                </div>
              </dl>
            </div>

            <form
              className="profile-form"
              onSubmit={(e) => void handleSubmit(e)}
            >
              <label className="form-field">
                <span>{t('profile.nickname')}</span>
                <input
                  type="text"
                  value={currentNickname}
                  onChange={(e) => setNickname(e.target.value)}
                  maxLength={40}
                  required
                  disabled={user.status === 'suspended'}
                />
              </label>

              <label className="form-field">
                <span>{t('profile.avatarUrl')}</span>
                <input
                  type="url"
                  value={currentAvatarUrl}
                  onChange={(e) => setAvatarUrl(e.target.value)}
                  placeholder="https://..."
                  maxLength={500}
                  disabled={user.status === 'suspended'}
                />
              </label>

              {message ? (
                <p className="form-feedback form-feedback--success" role="status">
                  {message}
                </p>
              ) : null}
              {error ? (
                <p className="form-feedback form-feedback--error" role="alert">
                  {error}
                </p>
              ) : null}

              <div className="profile-form__actions">
                <button
                  type="submit"
                  className="button button--primary"
                  disabled={saving || user.status === 'suspended'}
                >
                  {saving ? t('profile.saving') : t('profile.save')}
                </button>
              </div>
            </form>
          </section>
        )}
      </div>
    </main>
  )
}

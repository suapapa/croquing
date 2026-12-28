import { useEffect, useRef, useState } from 'react'
import {
  deleteMyAvatar,
  updateMyProfile,
  uploadMyAvatar,
} from '../api/authApi'
import { resolveMediaUrl } from '../api/drawingApi'
import { AvatarCropModal } from '../components/auth/AvatarCropModal'
import { PageHeader } from '../components/layout/PageHeader'
import { useAuth } from '../contexts/authContextValue'
import { t } from '../lib/i18n'

export function ProfilePage() {
  const { user, loading, oidcEnabled, login, setUser } = useAuth()
  const fileInputRef = useRef<HTMLInputElement | null>(null)
  const [nickname, setNickname] = useState<string | null>(null)
  const [cropSrc, setCropSrc] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [avatarBusy, setAvatarBusy] = useState(false)
  const [message, setMessage] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const currentNickname = nickname ?? user?.nickname ?? ''
  const currentAvatarUrl = user?.avatar_url ?? ''
  const isSuspended = user?.status === 'suspended'

  useEffect(() => {
    return () => {
      if (cropSrc) {
        URL.revokeObjectURL(cropSrc)
      }
    }
  }, [cropSrc])

  function handleFileChange(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    if (!file.type.startsWith('image/')) {
      setError(t('profile.invalidImage'))
      return
    }
    setMessage(null)
    setError(null)
    if (cropSrc) {
      URL.revokeObjectURL(cropSrc)
    }
    setCropSrc(URL.createObjectURL(file))
  }

  function closeCropModal() {
    if (cropSrc) {
      URL.revokeObjectURL(cropSrc)
    }
    setCropSrc(null)
  }

  async function handleConfirmCrop(blob: Blob) {
    setAvatarBusy(true)
    setMessage(null)
    setError(null)
    try {
      const res = await uploadMyAvatar(blob)
      setUser(res.user)
      setMessage(t('profile.avatarUploaded'))
      closeCropModal()
    } finally {
      setAvatarBusy(false)
    }
  }

  async function handleRemoveAvatar() {
    if (!user || !currentAvatarUrl) return
    setAvatarBusy(true)
    setMessage(null)
    setError(null)
    try {
      const res = await deleteMyAvatar()
      setUser(res.user)
      setMessage(t('profile.avatarRemoved'))
    } catch (err) {
      setError(
        err instanceof Error ? err.message : t('profile.avatarRemoveFailed'),
      )
    } finally {
      setAvatarBusy(false)
    }
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!user) return
    setSaving(true)
    setMessage(null)
    setError(null)
    try {
      const res = await updateMyProfile({
        nickname: currentNickname.trim(),
      })
      setUser(res.user)
      setNickname(res.user.nickname)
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
                    src={resolveMediaUrl(currentAvatarUrl)}
                    alt=""
                    className="profile-meta__avatar"
                  />
                ) : (
                  <span className="profile-meta__avatar profile-meta__avatar--fallback">
                    {(currentNickname[0] || '?').toUpperCase()}
                  </span>
                )}
              </div>
              <div className="profile-meta__info">
                <div className="profile-avatar-actions">
                  <input
                    ref={fileInputRef}
                    type="file"
                    accept="image/*"
                    className="sr-only"
                    onChange={handleFileChange}
                    disabled={isSuspended || avatarBusy}
                  />
                  <button
                    type="button"
                    className="button button--secondary"
                    onClick={() => fileInputRef.current?.click()}
                    disabled={isSuspended || avatarBusy}
                  >
                    {avatarBusy
                      ? t('profile.uploadingAvatar')
                      : t('profile.uploadAvatar')}
                  </button>
                  {currentAvatarUrl ? (
                    <button
                      type="button"
                      className="button button--ghost"
                      onClick={() => void handleRemoveAvatar()}
                      disabled={isSuspended || avatarBusy}
                    >
                      {t('profile.removeAvatar')}
                    </button>
                  ) : null}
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
                  disabled={isSuspended}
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
                  disabled={saving || avatarBusy || isSuspended}
                >
                  {saving ? t('profile.saving') : t('profile.save')}
                </button>
              </div>
            </form>
          </section>
        )}
      </div>

      {cropSrc ? (
        <AvatarCropModal
          imageSrc={cropSrc}
          onCancel={closeCropModal}
          onConfirm={handleConfirmCrop}
        />
      ) : null}
    </main>
  )
}

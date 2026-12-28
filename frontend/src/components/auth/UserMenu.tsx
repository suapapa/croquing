import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { resolveMediaUrl } from '../../api/drawingApi'
import { useAuth } from '../../contexts/authContextValue'
import { t } from '../../lib/i18n'
import type { UserRole } from '../../types/auth'

export function UserMenu() {
  const { user, loading, oidcEnabled, devMode, login, logout, devSignIn } =
    useAuth()
  const [menuOpen, setMenuOpen] = useState(false)
  const [devOpen, setDevOpen] = useState(false)
  const [devNick, setDevNick] = useState('')
  const [devRole, setDevRole] = useState<UserRole>('member')
  const [submitting, setSubmitting] = useState(false)
  const [devError, setDevError] = useState<string | null>(null)
  const containerRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (
        containerRef.current &&
        !containerRef.current.contains(event.target as Node)
      ) {
        setMenuOpen(false)
        setDevOpen(false)
      }
    }
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setMenuOpen(false)
        setDevOpen(false)
      }
    }
    document.addEventListener('mousedown', handleClickOutside)
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('mousedown', handleClickOutside)
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [])

  if (loading) {
    return null
  }

  if (!user) {
    if (!oidcEnabled && !devMode) {
      return null
    }

    async function handleDevSubmit(e: React.FormEvent) {
      e.preventDefault()
      if (!devNick.trim()) return
      setSubmitting(true)
      setDevError(null)
      try {
        await devSignIn(devNick.trim(), devRole)
        setDevOpen(false)
        setDevNick('')
      } catch (err) {
        setDevError(err instanceof Error ? err.message : 'Sign-in failed')
      } finally {
        setSubmitting(false)
      }
    }

    return (
      <div className="user-menu" ref={containerRef}>
        {oidcEnabled ? (
          <button
            type="button"
            className="button button--secondary user-menu__signin"
            onClick={() => login()}
          >
            {t('auth.signIn')}
          </button>
        ) : (
          <button
            type="button"
            className="button button--secondary user-menu__signin"
            onClick={() => setDevOpen((prev) => !prev)}
            aria-expanded={devOpen}
          >
            {t('auth.signIn')}
          </button>
        )}

        {devMode && oidcEnabled ? (
          <button
            type="button"
            className="button button--ghost user-menu__dev-trigger"
            onClick={() => setDevOpen((prev) => !prev)}
            aria-expanded={devOpen}
          >
            Dev
          </button>
        ) : null}

        {devOpen && devMode ? (
          <form
            className="user-menu__popover"
            onSubmit={(e) => void handleDevSubmit(e)}
          >
            <p className="user-menu__popover-title">{t('auth.devLoginTitle')}</p>
            <label className="user-menu__field">
              <span>{t('auth.devNickname')}</span>
              <input
                type="text"
                value={devNick}
                onChange={(e) => setDevNick(e.target.value)}
                placeholder="Artist"
                maxLength={40}
                required
                autoFocus
              />
            </label>
            <label className="user-menu__field">
              <span>{t('auth.devRole')}</span>
              <select
                value={devRole}
                onChange={(e) => setDevRole(e.target.value as UserRole)}
              >
                <option value="member">{t('auth.devRoleMember')}</option>
                <option value="admin">{t('auth.devRoleAdmin')}</option>
              </select>
            </label>
            {devError ? (
              <p className="user-menu__error" role="alert">
                {devError}
              </p>
            ) : null}
            <div className="user-menu__popover-actions">
              <button
                type="button"
                className="button button--ghost"
                onClick={() => setDevOpen(false)}
              >
                {t('auth.cancel')}
              </button>
              <button
                type="submit"
                className="button button--primary"
                disabled={submitting || !devNick.trim()}
              >
                {submitting ? t('auth.signingIn') : t('auth.devSubmit')}
              </button>
            </div>
          </form>
        ) : null}
      </div>
    )
  }

  const initial = (user.nickname.trim()[0] || '?').toUpperCase()

  return (
    <div className="user-menu" ref={containerRef}>
      <button
        type="button"
        className="user-menu__trigger"
        onClick={() => setMenuOpen((prev) => !prev)}
        aria-expanded={menuOpen}
        aria-haspopup="menu"
        aria-label={t('auth.menuAria')}
      >
        {user.avatar_url ? (
          <img
            src={resolveMediaUrl(user.avatar_url)}
            alt=""
            className="user-menu__avatar"
          />
        ) : (
          <span className="user-menu__avatar user-menu__avatar--fallback">
            {initial}
          </span>
        )}
        <span className="user-menu__name">{user.nickname}</span>
      </button>

      {menuOpen ? (
        <div className="user-menu__dropdown" role="menu">
          <Link
            to="/profile"
            className="user-menu__item"
            role="menuitem"
            onClick={() => setMenuOpen(false)}
          >
            {t('auth.profile')}
          </Link>
          <Link
            to="/me/drawings"
            className="user-menu__item"
            role="menuitem"
            onClick={() => setMenuOpen(false)}
          >
            {t('auth.myDrawings')}
          </Link>
          {user.role === 'admin' ? (
            <Link
              to="/admin/users"
              className="user-menu__item"
              role="menuitem"
              onClick={() => setMenuOpen(false)}
            >
              {t('auth.manageMembers')}
            </Link>
          ) : null}
          <hr className="user-menu__divider" />
          <button
            type="button"
            className="user-menu__item user-menu__item--danger"
            role="menuitem"
            onClick={() => {
              setMenuOpen(false)
              void logout()
            }}
          >
            {t('auth.signOut')}
          </button>
        </div>
      ) : null}
    </div>
  )
}

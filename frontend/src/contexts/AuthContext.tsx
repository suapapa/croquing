import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import {
  fetchMe,
  getLoginUrl,
  postDevLogin,
  postLogout,
} from '../api/authApi'
import type { User, UserRole } from '../types/auth'
import { AuthContext, type AuthContextValue } from './authContextValue'

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)
  const [oidcEnabled, setOidcEnabled] = useState(false)
  const [devMode, setDevMode] = useState(false)

  const refresh = useCallback(async () => {
    try {
      const data = await fetchMe()
      setUser(data.authenticated ? data.user : null)
      setOidcEnabled(data.oidc_enabled)
      setDevMode(data.dev_mode)
    } catch {
      setUser(null)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    let cancelled = false
    fetchMe()
      .then((data) => {
        if (cancelled) return
        setUser(data.authenticated ? data.user : null)
        setOidcEnabled(data.oidc_enabled)
        setDevMode(data.dev_mode)
      })
      .catch(() => {
        if (!cancelled) {
          setUser(null)
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false)
        }
      })
    return () => {
      cancelled = true
    }
  }, [])

  const login = useCallback((nextPath?: string) => {
    window.location.assign(getLoginUrl(nextPath))
  }, [])

  const logout = useCallback(async () => {
    try {
      const res = await postLogout()
      setUser(null)
      if (res.logout_url) {
        window.location.assign(res.logout_url)
      }
    } catch {
      setUser(null)
    }
  }, [])

  const devSignIn = useCallback(async (nickname: string, role?: UserRole) => {
    const res = await postDevLogin({ nickname, role })
    setUser(res.user)
  }, [])

  const value = useMemo<AuthContextValue>(
    () => ({
      user,
      authenticated: user !== null,
      loading,
      oidcEnabled,
      devMode,
      isSuspended: user?.status === 'suspended',
      refresh,
      login,
      logout,
      devSignIn,
      setUser,
    }),
    [user, loading, oidcEnabled, devMode, refresh, login, logout, devSignIn],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

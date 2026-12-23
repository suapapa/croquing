import { createContext, useContext } from 'react'
import type { User, UserRole } from '../types/auth'

export interface AuthContextValue {
  user: User | null
  authenticated: boolean
  loading: boolean
  oidcEnabled: boolean
  devMode: boolean
  isSuspended: boolean
  refresh: () => Promise<void>
  login: (nextPath?: string) => void
  logout: () => Promise<void>
  devSignIn: (nickname: string, role?: UserRole) => Promise<void>
  setUser: (u: User | null) => void
}

export const AuthContext = createContext<AuthContextValue | null>(null)

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) {
    throw new Error('useAuth must be used inside AuthProvider')
  }
  return ctx
}

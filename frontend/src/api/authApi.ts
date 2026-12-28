import { getApiBase } from '../config/env'
import { apiRequest } from './client'
import type {
  AdminUserListResponse,
  MeResponse,
  User,
  UserRole,
  UserStatus,
} from '../types/auth'

export function getLoginUrl(nextPath?: string): string {
  const next = nextPath || window.location.pathname + window.location.search
  return `${getApiBase()}/auth/login?next=${encodeURIComponent(next)}`
}

export function fetchMe(): Promise<MeResponse> {
  return apiRequest<MeResponse>('/api/me')
}

export function postLogout(): Promise<{
  logged_out: boolean
  logout_url?: string
}> {
  return apiRequest('/auth/logout', { method: 'POST' })
}

export function postDevLogin(payload: {
  nickname: string
  email?: string
  role?: UserRole
}): Promise<{ user: User }> {
  return apiRequest('/auth/dev-login', {
    method: 'POST',
    body: payload,
  })
}

export function updateMyProfile(payload: {
  nickname: string
}): Promise<{ user: User }> {
  return apiRequest('/api/me', {
    method: 'PATCH',
    body: payload,
  })
}

export function uploadMyAvatar(blob: Blob): Promise<{ user: User }> {
  const form = new FormData()
  form.append('file', blob, 'avatar.webp')
  return apiRequest('/api/me/avatar', {
    method: 'POST',
    body: form,
  })
}

export function deleteMyAvatar(): Promise<{ user: User }> {
  return apiRequest('/api/me/avatar', {
    method: 'DELETE',
  })
}

export function listAdminUsers(params: {
  q?: string
  role?: string
  status?: string
  page?: number
  per_page?: number
}): Promise<AdminUserListResponse> {
  const query = new URLSearchParams()
  if (params.q) query.set('q', params.q)
  if (params.role) query.set('role', params.role)
  if (params.status) query.set('status', params.status)
  if (params.page) query.set('page', String(params.page))
  if (params.per_page) query.set('per_page', String(params.per_page))
  const suffix = query.toString() ? `?${query.toString()}` : ''
  return apiRequest<AdminUserListResponse>(`/api/admin/users${suffix}`)
}

export function updateAdminUser(
  userId: string,
  payload: { role?: UserRole; status?: UserStatus },
): Promise<{ user: User }> {
  return apiRequest(`/api/admin/users/${encodeURIComponent(userId)}`, {
    method: 'PATCH',
    body: payload,
  })
}

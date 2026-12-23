export type UserRole = 'member' | 'admin'
export type UserStatus = 'active' | 'suspended'

export interface User {
  id: string
  email: string
  nickname: string
  avatar_url: string
  role: UserRole
  status: UserStatus
  created_at: string
  updated_at: string
  last_login_at: string
}

export interface PublicProfile {
  id: string
  nickname: string
  avatar_url: string
}

export interface MeResponse {
  authenticated: boolean
  user: User | null
  oidc_enabled: boolean
  dev_mode: boolean
}

export interface AdminUserListResponse {
  users: User[]
  total: number
  page: number
  per_page: number
}

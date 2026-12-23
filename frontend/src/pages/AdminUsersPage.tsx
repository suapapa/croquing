import { useEffect, useState } from 'react'
import { listAdminUsers, updateAdminUser } from '../api/authApi'
import { PageHeader } from '../components/layout/PageHeader'
import { useAuth } from '../contexts/authContextValue'
import { t } from '../lib/i18n'
import type {
  AdminUserListResponse,
  UserRole,
  UserStatus,
} from '../types/auth'

export function AdminUsersPage() {
  const { user: me, loading: authLoading } = useAuth()
  const [query, setQuery] = useState('')
  const [roleFilter, setRoleFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState('')
  const [page, setPage] = useState(1)
  const [data, setData] = useState<AdminUserListResponse | null>(null)
  const [loading, setLoading] = useState(false)
  const [busyId, setBusyId] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const isSiteAdmin = me?.role === 'admin' && me.status === 'active'

  useEffect(() => {
    if (!isSiteAdmin) return
    let cancelled = false
    const timer = window.setTimeout(() => {
      setLoading(true)
      listAdminUsers({
        q: query.trim() || undefined,
        role: roleFilter || undefined,
        status: statusFilter || undefined,
        page,
        per_page: 25,
      })
        .then((res) => {
          if (!cancelled) {
            setData(res)
            setError(null)
          }
        })
        .catch((err: unknown) => {
          if (!cancelled) {
            setError(err instanceof Error ? err.message : 'Failed to load members')
          }
        })
        .finally(() => {
          if (!cancelled) {
            setLoading(false)
          }
        })
    }, 150)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [isSiteAdmin, query, roleFilter, statusFilter, page])

  async function handleUpdate(
    targetId: string,
    patch: { role?: UserRole; status?: UserStatus },
  ) {
    setBusyId(targetId)
    setError(null)
    try {
      const res = await updateAdminUser(targetId, patch)
      setData((prev) =>
        prev
          ? {
              ...prev,
              users: prev.users.map((u) => (u.id === targetId ? res.user : u)),
            }
          : prev,
      )
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Update failed')
    } finally {
      setBusyId(null)
    }
  }

  const totalPages = data ? Math.max(1, Math.ceil(data.total / data.per_page)) : 1

  return (
    <main className="subpage">
      <PageHeader />
      <div className="subpage__container">
        <header className="subpage__intro">
          <h1>{t('adminUsers.title')}</h1>
          <p>{t('adminUsers.lead')}</p>
        </header>

        {authLoading ? (
          <p className="subpage__status">{t('admin.loading')}</p>
        ) : !isSiteAdmin ? (
          <section className="subpage__card">
            <p>{t('adminUsers.noAccess')}</p>
          </section>
        ) : (
          <section className="subpage__card">
            <div className="admin-users__filters">
              <input
                type="search"
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value)
                  setPage(1)
                }}
                placeholder={t('adminUsers.searchPlaceholder')}
                aria-label={t('adminUsers.searchPlaceholder')}
                className="admin-users__search"
              />
              <select
                value={roleFilter}
                onChange={(e) => {
                  setRoleFilter(e.target.value)
                  setPage(1)
                }}
                aria-label={t('adminUsers.colRole')}
              >
                <option value="">{t('adminUsers.allRoles')}</option>
                <option value="member">{t('adminUsers.roleMember')}</option>
                <option value="admin">{t('adminUsers.roleAdmin')}</option>
              </select>
              <select
                value={statusFilter}
                onChange={(e) => {
                  setStatusFilter(e.target.value)
                  setPage(1)
                }}
                aria-label={t('adminUsers.colStatus')}
              >
                <option value="">{t('adminUsers.allStatuses')}</option>
                <option value="active">{t('adminUsers.statusActive')}</option>
                <option value="suspended">
                  {t('adminUsers.statusSuspended')}
                </option>
              </select>
              {data ? (
                <span className="admin-users__count">
                  {t('adminUsers.totalCount', { count: data.total })}
                </span>
              ) : null}
            </div>

            {error ? (
              <p className="form-feedback form-feedback--error" role="alert">
                {error}
              </p>
            ) : null}

            {loading && !data ? (
              <p className="subpage__status">{t('admin.loading')}</p>
            ) : !data || data.users.length === 0 ? (
              <p className="subpage__status">{t('adminUsers.empty')}</p>
            ) : (
              <div className="admin-users__table-wrap">
                <table className="admin-users__table">
                  <thead>
                    <tr>
                      <th>{t('adminUsers.colMember')}</th>
                      <th>{t('adminUsers.colRole')}</th>
                      <th>{t('adminUsers.colStatus')}</th>
                      <th>{t('adminUsers.colLastLogin')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.users.map((u) => {
                      const isSelf = u.id === me?.id
                      const disabled = busyId === u.id || isSelf
                      return (
                        <tr key={u.id}>
                          <td>
                            <div className="admin-users__member-cell">
                              <strong>{u.nickname}</strong>
                              <span>{u.email || '—'}</span>
                            </div>
                          </td>
                          <td>
                            <select
                              value={u.role}
                              disabled={disabled}
                              aria-label={`${u.nickname} ${t('adminUsers.colRole')}`}
                              onChange={(e) =>
                                void handleUpdate(u.id, {
                                  role: e.target.value as UserRole,
                                })
                              }
                            >
                              <option value="member">
                                {t('adminUsers.roleMember')}
                              </option>
                              <option value="admin">
                                {t('adminUsers.roleAdmin')}
                              </option>
                            </select>
                          </td>
                          <td>
                            <select
                              value={u.status}
                              disabled={disabled}
                              aria-label={`${u.nickname} ${t('adminUsers.colStatus')}`}
                              onChange={(e) =>
                                void handleUpdate(u.id, {
                                  status: e.target.value as UserStatus,
                                })
                              }
                            >
                              <option value="active">
                                {t('adminUsers.statusActive')}
                              </option>
                              <option value="suspended">
                                {t('adminUsers.statusSuspended')}
                              </option>
                            </select>
                          </td>
                          <td>
                            <time dateTime={u.last_login_at}>
                              {new Date(u.last_login_at).toLocaleString()}
                            </time>
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            )}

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
          </section>
        )}
      </div>
    </main>
  )
}

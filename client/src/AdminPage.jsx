import { useCallback, useEffect, useState } from 'react'
import { fetchAdminQuotaRequests, fetchAdminUsers } from './api'
import { formatSize } from './fileRules'
import { STATUS_LABELS } from './quotaStatus'
import { clearSession, getSession } from './session'

export default function AdminPage({ onSessionExpired }) {
  const [users, setUsers] = useState(null)
  const [requests, setRequests] = useState(null)
  const [status, setStatus] = useState('PENDING')
  const [error, setError] = useState(null)

  const load = useCallback(
    async (fetchData, setData) => {
      const session = getSession()
      if (!session) {
        onSessionExpired?.()
        return
      }
      try {
        setData(await fetchData(session.token))
      } catch (err) {
        if (err.status === 401) {
          clearSession()
          onSessionExpired?.()
        } else {
          setError(err.message)
        }
      }
    },
    [onSessionExpired],
  )

  useEffect(() => {
    load(fetchAdminUsers, (data) => setUsers(data.users))
  }, [load])

  useEffect(() => {
    let outdated = false
    load(
      (token) => fetchAdminQuotaRequests(token, status),
      (data) => !outdated && setRequests(data.requests),
    )
    return () => {
      outdated = true
    }
  }, [load, status])

  if (error) {
    return (
      <p className="error" role="alert">
        {error}
      </p>
    )
  }

  return (
    <section>
      <div className="section-header">
        <h3 className="list-heading">Quota requests</h3>
        <select aria-label="Filter by status" value={status} onChange={(e) => setStatus(e.target.value)}>
          <option value="">All</option>
          {Object.entries(STATUS_LABELS).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
      </div>
      {!requests && <p className="muted">Loading...</p>}
      {requests?.length === 0 && <p className="empty">There are no requests.</p>}
      <ul className="folder-list">
        {requests?.map((request) => (
          <li key={request.id} className="folder-item admin-item">
            <span className="admin-person">
              <strong>
                {request.user.firstName} {request.user.lastName}
              </strong>
              <span className="folder-meta">{request.user.email}</span>
            </span>
            <span>
              {formatSize(request.currentQuotaBytes)} &rarr; {formatSize(request.requestedQuotaBytes)}
            </span>
            <span className="folder-meta">{STATUS_LABELS[request.status] ?? request.status}</span>
            <time className="folder-meta" dateTime={request.createdAt}>
              {new Date(request.createdAt).toLocaleString(undefined, { dateStyle: 'short', timeStyle: 'short' })}
            </time>
          </li>
        ))}
      </ul>

      <h3 className="list-heading">Users</h3>
      {!users && <p className="muted">Loading...</p>}
      <ul className="folder-list">
        {users?.map((user) => (
          <li key={user.id} className="folder-item admin-item">
            <span className="admin-person">
              <strong>
                {user.firstName} {user.lastName}
              </strong>
              <span className="folder-meta">{user.email}</span>
            </span>
            <span className="folder-meta">
              {user.usedBytes === null ? 'Usage unavailable' : `${formatSize(user.usedBytes)} used`}
            </span>
            <span className="folder-meta">{formatSize(user.quotaBytes)} quota</span>
          </li>
        ))}
      </ul>
    </section>
  )
}
import { useCallback, useEffect, useState } from 'react'
import { fetchQuotaRequests, fetchStorageUsage, submitQuotaRequest } from './api'
import { formatSize } from './fileRules'
import { clearSession, getSession } from './session'
import StorageUsage from './StorageUsage'

const GB = 1024 ** 3

const STATUS_LABELS = {
  PENDING: 'Pending',
  APPROVED: 'Approved',
  REJECTED: 'Rejected',
}

function validateQuota(value, currentBytes, maxBytes) {
  if (!/^\d+$/.test(value.trim())) return 'Enter a whole number of GB'
  const bytes = Number(value) * GB
  if (bytes <= currentBytes) return `New quota must be higher than ${formatSize(currentBytes)}`
  if (bytes > maxBytes) return `New quota can be at most ${formatSize(maxBytes)}`
  return null
}

export default function StoragePage({ onSessionExpired }) {
  const [data, setData] = useState(null)
  const [usage, setUsage] = useState(null)
  const [loadError, setLoadError] = useState(null)
  const [value, setValue] = useState('')
  const [error, setError] = useState(null)
  const [submitting, setSubmitting] = useState(false)

  const handleError = useCallback(
    (err, showError) => {
      if (err.status === 401) {
        clearSession()
        onSessionExpired?.()
      } else {
        showError(err.message)
      }
    },
    [onSessionExpired],
  )

  const load = useCallback(async () => {
    const session = getSession()
    if (!session) {
      onSessionExpired?.()
      return
    }
    setLoadError(null)
    fetchStorageUsage(session.token).then(setUsage, () => setUsage(null))
    try {
      setData(await fetchQuotaRequests(session.token))
    } catch (err) {
      handleError(err, setLoadError)
    }
  }, [handleError, onSessionExpired])

  useEffect(() => {
    load()
  }, [load])

  async function handleSubmit(event) {
    event.preventDefault()

    const problem = validateQuota(value, data.quotaBytes, data.maxQuotaBytes)
    if (problem) {
      setError(problem)
      return
    }
    const session = getSession()
    if (!session) {
      onSessionExpired?.()
      return
    }

    setSubmitting(true)
    setError(null)
    try {
      await submitQuotaRequest(session.token, Number(value) * GB)
      setValue('')
      await load()
    } catch (err) {
      handleError(err, setError)
    } finally {
      setSubmitting(false)
    }
  }

  if (loadError) {
    return (
      <p className="error" role="alert">
        {loadError}
      </p>
    )
  }
  if (!data) return <p className="muted">Loading...</p>

  const hasPending = data.requests.some((request) => request.status === 'PENDING')
  const atMaximum = data.quotaBytes >= data.maxQuotaBytes

  return (
    <section>
      <StorageUsage usage={usage} />

      <h3 className="list-heading">Request more storage</h3>
      {hasPending && <p className="muted">Your request is waiting for an administrator.</p>}
      {!hasPending && atMaximum && <p className="muted">You already have the maximum quota.</p>}
      {!hasPending && !atMaximum && (
        <form className="folder-form" onSubmit={handleSubmit} noValidate>
          <div className="field">
            <input
              aria-label="New quota in GB"
              placeholder="New quota in GB"
              inputMode="numeric"
              value={value}
              onChange={(e) => setValue(e.target.value)}
              aria-invalid={error ? 'true' : undefined}
            />
            {error && (
              <p className="field-error" role="alert">
                {error}
              </p>
            )}
            <p className="muted upload-hint">
              Current: {formatSize(data.quotaBytes)} &middot; up to {formatSize(data.maxQuotaBytes)}
            </p>
          </div>
          <button className="btn primary" type="submit" disabled={submitting}>
            {submitting && <span className="spinner" aria-hidden="true" />}
            Send request
          </button>
        </form>
      )}

      <h3 className="list-heading">My requests</h3>
      {data.requests.length === 0 && <p className="empty">You have no requests yet.</p>}
      <ul className="folder-list">
        {data.requests.map((request) => (
          <li key={request.id} className="folder-item">
            <span className="file-name">
              {formatSize(request.currentQuotaBytes)} &rarr; {formatSize(request.requestedQuotaBytes)}
            </span>
            <span className="folder-meta">{STATUS_LABELS[request.status] ?? request.status}</span>
            <time className="folder-meta" dateTime={request.createdAt}>
              {new Date(request.createdAt).toLocaleString(undefined, { dateStyle: 'short', timeStyle: 'short' })}
            </time>
          </li>
        ))}
      </ul>
    </section>
  )
}
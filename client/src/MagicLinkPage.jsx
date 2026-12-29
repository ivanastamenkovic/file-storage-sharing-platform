import { useEffect, useRef, useState } from 'react'
import { verifyMagicLink } from './api'
import { saveSession } from './session'
import { AlertIcon } from './icons'

export default function MagicLinkPage() {
  const [token] = useState(() => new URLSearchParams(window.location.search).get('token'))
  const [error, setError] = useState(token ? null : 'This sign-in link is missing its token.')
  const started = useRef(false)

  useEffect(() => {
    if (!token || started.current) return
    started.current = true

    window.history.replaceState(null, '', window.location.pathname)

    verifyMagicLink(token)
      .then(async (session) => {
        await saveSession({ ...session, mustChangePassword: false })
        window.location.assign('/')
      })
      .catch((err) => setError(err.message))
  }, [token])

  if (error) {
    return (
      <section className="auth-card centered" aria-live="polite">
        <div className="status-icon error">
          <AlertIcon size={28} />
        </div>
        <h2>Link not valid</h2>
        <p role="alert" className="auth-subtitle">
          {error}
        </p>
        <a href="/request-magic-link" className="btn primary block">
          Request a new link
        </a>
      </section>
    )
  }

  return (
    <section className="auth-card centered" aria-live="polite">
      <span className="spinner" aria-hidden="true" />
      <h2>Signing you in...</h2>
    </section>
  )
}
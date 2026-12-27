import NotificationsPage from './NotificationsPage'
import RegisterPage from './RegisterPage'
import ConfirmPage from './ConfirmPage'
import LoginPage from './LoginPage'
import ForgotPasswordPage from './ForgotPasswordPage'
import ResetPasswordPage from './ResetPasswordPage'
import ChangePasswordPage from './ChangePasswordPage'
import MagicLinkRequestPage from './MagicLinkRequestPage'
import MagicLinkPage from './MagicLinkPage'
import FoldersPage from './FoldersPage'
import StoragePage from './StoragePage'
import AdminPage from './AdminPage'
import { CloudIcon } from './icons'
import { clearSession, getSession } from './session'
import { logout } from './api'


const CHANGE_PASSWORD_PATH = '/change-password'

const ROUTES = {
  '/register': RegisterPage,
  '/confirm': ConfirmPage,
  '/login': LoginPage,
  '/forgot-password': ForgotPasswordPage,
  '/reset-password': ResetPasswordPage,
  '/request-magic-link': MagicLinkRequestPage,
  '/magic-link': MagicLinkPage,
  '/notifications': NotificationsPage,
  '/storage': StoragePage,
  '/admin': AdminPage,
  [CHANGE_PASSWORD_PATH]: ChangePasswordPage,
}

function handleSessionExpired() {
  clearSession()
  window.location.assign('/login')
}

async function handleSignOut() {
  const session = getSession()
  if (session) {
    try {
      await logout(session.token)
    } catch {
      // The server could not be reached or the token was already invalid;
      // the local session is cleared either way.
    }
  }
  clearSession()
  window.location.assign('/login')
}

export default function App() {
  const path = window.location.pathname
  const session = getSession()
  const passwordExpired = Boolean(session?.mustChangePassword)
  const Page = passwordExpired ? ChangePasswordPage : (ROUTES[path] ?? FoldersPage)

  if (passwordExpired && path !== CHANGE_PASSWORD_PATH) {
    window.history.replaceState(null, '', CHANGE_PASSWORD_PATH)
  }

  const nav = passwordExpired
    ? []
    : session
      ? [
        { href: '/', label: 'Files' },
        { href: '/notifications', label: 'Notifications' },
        { href: '/storage', label: 'Storage' },
        ...(session.user.role === 'ADMIN' ? [{ href: '/admin', label: 'Admin' }] : []),
        { href: CHANGE_PASSWORD_PATH, label: 'Change password' },
      ]
      : [
        { href: '/login', label: 'Sign in' },
        { href: '/register', label: 'Register' },
      ]

  return (
    <>
      <header className="app-bar">
        <div className="app-bar-inner">
          <a href="/" className="brand">
            <span className="brand-mark">
              <CloudIcon />
            </span>
            File Storage and Sharing
          </a>
          <nav className="app-nav" aria-label="Main">
            {nav.map((item) => (
              <a key={item.href} href={item.href} aria-current={path === item.href ? 'page' : undefined}>
                {item.label}
              </a>
            ))}
            {session && (
              <>
                <span className="app-user" title={session.user.email}>
                  {session.user.firstName}
                </span>
                <button type="button" className="nav-button" onClick={handleSignOut}>
                  Sign out
                </button>
              </>
            )}
          </nav>
        </div>
      </header>
      <main className="container">
        <Page onSessionExpired={handleSessionExpired} />
      </main>
    </>
  )
}


const KEY = 'session'
const DB_NAME = 'session-key'
const STORE = 'keys'
const IV_LENGTH = 12

let current = null

function withKeyStore(mode, action) {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open(DB_NAME, 1)
    open.onupgradeneeded = () => open.result.createObjectStore(STORE)
    open.onerror = () => reject(open.error)
    open.onsuccess = () => {
      const db = open.result
      const transaction = db.transaction(STORE, mode)
      const request = action(transaction.objectStore(STORE))
      transaction.oncomplete = () => {
        db.close()
        resolve(request.result)
      }
      transaction.onabort = () => {
        db.close()
        reject(transaction.error)
      }
    }
  })
}

async function encrypt(session) {
  const key = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt'])
  const iv = crypto.getRandomValues(new Uint8Array(IV_LENGTH))
  const data = new TextEncoder().encode(JSON.stringify(session))
  const encrypted = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, key, data))

  await withKeyStore('readwrite', (store) => store.put(key, KEY))
  return btoa(String.fromCharCode(...iv, ...encrypted))
}

async function decrypt(stored) {
  const bytes = Uint8Array.from(atob(stored), (c) => c.charCodeAt(0))
  const key = await withKeyStore('readonly', (store) => store.get(KEY))
  const data = await crypto.subtle.decrypt(
    { name: 'AES-GCM', iv: bytes.slice(0, IV_LENGTH) },
    key,
    bytes.slice(IV_LENGTH),
  )
  return JSON.parse(new TextDecoder().decode(data))
}

export async function loadSession() {
  try {
    const stored = localStorage.getItem(KEY)
    current = stored ? await decrypt(stored) : null
  } catch {
    clearSession()
  }
}

export function getSession() {
  if (!current?.token || !(new Date(current.expiresAt) > new Date())) return null
  return current
}

export async function saveSession(session) {
  current = session
  try {
    localStorage.setItem(KEY, await encrypt(session))
  } catch {
    // storage unavailable; the session lasts only for this page
  }
}

export function clearSession() {
  current = null
  try {
    localStorage.removeItem(KEY)
  } catch {
    // nothing to clear
  }
}

window.addEventListener('storage', (e) => {
  if (e.key === KEY || e.key === null) loadSession()
})
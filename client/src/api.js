export class ApiError extends Error {
  constructor(message, { status, code, fields, body } = {}) {
    super(message)
    this.status = status
    this.code = code
    this.fields = fields ?? {}
    this.body = body ?? null
  }
}

function openPasswordChange(code) {
  if (code === 'PASSWORD_CHANGE_REQUIRED') window.location.assign('/change-password')
}

async function requestJSON(url, { method = 'GET', body, token } = {}, fallbackMessage) {
  const headers = {}
  const isForm = body instanceof FormData
  if (body !== undefined && !isForm) headers['Content-Type'] = 'application/json'
  if (token) headers.Authorization = `Bearer ${token}`

  let res
  try {
    res = await fetch(url, {
      method,
      headers,
      body: body === undefined ? undefined : isForm ? body : JSON.stringify(body),
    })
  } catch {
    throw new ApiError('Could not reach the server, check your connection')
  }

  let data = null
  try {
    data = await res.json()
  } catch {
    // response was not JSON
  }

  if (!res.ok) {
    openPasswordChange(data?.error)
    throw new ApiError(data?.message || fallbackMessage, {
      status: res.status,
      code: data?.error,
      fields: data?.fields,
      body: data,
    })
  }
  return data
}

function postJSON(url, body, fallbackMessage) {
  return requestJSON(url, { method: 'POST', body }, fallbackMessage)
}

export function registerUser(form) {
  return postJSON('/api/users/register', form, 'Registration failed')
}

export function confirmAccount(token) {
  return postJSON('/api/users/confirm', { token }, 'Could not confirm your account')
}

export function login(email, password) {
  return postJSON('/api/users/login', { email, password }, 'Could not sign in')
}

export function verifyLoginCode(challengeId, otp) {
  return postJSON('/api/users/login/verify', { challengeId, otp }, 'Could not verify the code')
}

export function requestPasswordReset(email) {
  return postJSON('/api/users/password-reset/request', { email }, 'Could not send the reset link')
}

export function confirmPasswordReset(token, password, confirmPassword) {
  return postJSON(
    '/api/users/password-reset/confirm',
    { token, password, confirmPassword },
    'Could not reset your password',
  )
}

export function requestMagicLink(email) {
  return postJSON('/api/users/magic-link/request', { email }, 'Could not send the sign-in link')
}

export function verifyMagicLink(token) {
  return postJSON('/api/users/magic-link/verify', { token }, 'Could not sign you in with this link')
}

export function fetchPasswordStatus(token) {
  return requestJSON('/api/users/password/status', { token }, 'Could not load your password details')
}

export function changePassword(token, form) {
  return requestJSON(
    '/api/users/password/change',
    { method: 'POST', body: form, token },
    'Could not change your password',
  )
}

export function logout(token) {
  return requestJSON('/api/users/logout', { method: 'POST', token }, 'Could not sign out')
}

export function fetchNotifications(token) {
  return requestJSON('/api/notifications/', { token }, 'Could not load notifications')
}

export function fetchFolderContent(token, parentId) {
  const query = parentId ? `?parentId=${encodeURIComponent(parentId)}` : ''
  return requestJSON(`/api/files/folders${query}`, { token }, 'Could not load folders')
}

export function fetchStorageUsage(token) {
  return requestJSON('/api/files/usage', { token }, 'Could not load storage usage')
}

export function fetchQuotaRequests(token) {
  return requestJSON('/api/users/quota-requests', { token }, 'Could not load your requests')
}

export function submitQuotaRequest(token, quotaBytes) {
  return requestJSON(
    '/api/users/quota-requests',
    { method: 'POST', body: { quotaBytes }, token },
    'Could not send the request',
  )
}

export function fetchAdminUsers(token) {
  return requestJSON('/api/users/admin/users', { token }, 'Could not load users')
}

export function fetchAdminQuotaRequests(token, status) {
  const query = status ? `?status=${encodeURIComponent(status)}` : ''
  return requestJSON(`/api/users/admin/quota-requests${query}`, { token }, 'Could not load quota requests')
}

export function decideQuotaRequest(token, requestId, status) {
  return requestJSON(
    `/api/users/admin/quota-requests/${encodeURIComponent(requestId)}/decision`,
    { method: 'POST', body: { status }, token },
    'Could not save the decision',
  )
}

export function createFolder(token, name, parentId) {
  return requestJSON(
    '/api/files/folders',
    { method: 'POST', body: { name, parentId: parentId || '' }, token },
    'Could not create the folder',
  )
}

export function renameFolder(token, folderId, name) {
  return requestJSON(
    `/api/files/folders/${encodeURIComponent(folderId)}`,
    { method: 'PATCH', body: { name }, token },
    'Could not rename the folder',
  )
}

export function deleteFolder(token, folderId) {
  return requestJSON(
    `/api/files/folders/${encodeURIComponent(folderId)}`,
    { method: 'DELETE', token },
    'Could not delete the folder',
  )
}

export function uploadFile(token, file, parentId) {
  const form = new FormData()
  form.append('parentId', parentId || '')
  form.append('file', file)
  return requestJSON(
    '/api/files/files',
    { method: 'POST', body: form, token },
    'Could not upload the file',
  )
}

export function replaceFileContent(token, fileId, file) {
  const form = new FormData()
  form.append('file', file)
  return requestJSON(
    `/api/files/files/${encodeURIComponent(fileId)}/content`,
    { method: 'PUT', body: form, token },
    'Could not upload the new version',
  )
}

export function renameFile(token, fileId, name) {
  return requestJSON(
    `/api/files/files/${encodeURIComponent(fileId)}`,
    { method: 'PATCH', body: { name }, token },
    'Could not rename the file',
  )
}

export async function downloadFile(token, fileId) {
  let res
  try {
    res = await fetch(`/api/files/files/${encodeURIComponent(fileId)}/download`, {
      headers: { Authorization: `Bearer ${token}` },
    })
  } catch {
    throw new ApiError('Could not reach the server, check your connection')
  }

  if (!res.ok) {
    const data = await res.json().catch(() => null)
    openPasswordChange(data?.error)
    throw new ApiError(data?.message || 'Could not download the file', {
      status: res.status,
      code: data?.error,
      body: data,
    })
  }
  return res.blob()
}

export function deleteFile(token, fileId) {
  return requestJSON(
    `/api/files/files/${encodeURIComponent(fileId)}`,
    { method: 'DELETE', token },
    'Could not delete the file',
  )
}

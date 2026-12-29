import { validateName } from './folderRules'

export const MAX_FILE_SIZE = 25 * 1024 * 1024

const EXTENSIONS_BY_TYPE = {
  'text/plain': ['.txt'],
  'image/png': ['.png'],
  'image/jpeg': ['.jpg', '.jpeg'],
  'image/gif': ['.gif'],
  'image/webp': ['.webp'],
  'application/pdf': ['.pdf'],
}
export const ALLOWED_EXTENSIONS = Object.values(EXTENSIONS_BY_TYPE).flat()

export function formatSize(bytes) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`
}

function extensionOf(name) {
  const trimmed = name.trim()
  const dot = trimmed.lastIndexOf('.')
  return dot === -1 ? '' : trimmed.slice(dot).toLowerCase()
}

export function validateFileRename(newName, contentType) {
  const nameProblem = validateName(newName, 'File')
  if (nameProblem) return nameProblem

  const allowed = EXTENSIONS_BY_TYPE[contentType] ?? []
  if (!allowed.includes(extensionOf(newName))) return `File name must end with ${allowed.join(' or ')}`
  return null
}

export function validateFile(file) {
  if (!file) return 'Choose a file to upload'

  const nameProblem = validateName(file.name, 'File')
  if (nameProblem) return nameProblem

  if (!ALLOWED_EXTENSIONS.includes(extensionOf(file.name))) {
    return `This file type is not allowed. Allowed types: ${ALLOWED_EXTENSIONS.join(', ')}`
  }
  if (file.size > MAX_FILE_SIZE) {
    return `File is too large (maximum ${formatSize(MAX_FILE_SIZE)})`
  }
  return null
}
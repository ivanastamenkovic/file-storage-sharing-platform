import { validateName } from './folderRules'

export const MAX_FILE_SIZE = 25 * 1024 * 1024
export const ALLOWED_EXTENSIONS = ['.txt', '.png', '.jpg', '.jpeg', '.gif', '.webp', '.pdf']

export function formatSize(bytes) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`
}

export function validateFile(file) {
  if (!file) return 'Choose a file to upload'

  const nameProblem = validateName(file.name, 'File')
  if (nameProblem) return nameProblem

  const dot = file.name.lastIndexOf('.')
  const extension = dot === -1 ? '' : file.name.slice(dot).toLowerCase()
  if (!ALLOWED_EXTENSIONS.includes(extension)) {
    return `This file type is not allowed. Allowed types: ${ALLOWED_EXTENSIONS.join(', ')}`
  }
  if (file.size > MAX_FILE_SIZE) {
    return `File is too large (maximum ${formatSize(MAX_FILE_SIZE)})`
  }
  return null
}
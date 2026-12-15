export const MAX_NAME_LENGTH = 255

const FORBIDDEN_CHARACTERS = /[\\/:*?"<>|]/

function hasControlCharacter(value) {
  for (const ch of value) {
    const code = ch.codePointAt(0)
    if (code <= 0x1f || (code >= 0x7f && code <= 0x9f)) return true
  }
  return false
}

// Returns an error message, or null when the name is acceptable.
export function validateName(raw, label) {
  const name = raw.trim()
  if (name === '') return `${label} name must not be empty`
  if ([...name].length > MAX_NAME_LENGTH) {
    return `${label} name must be at most ${MAX_NAME_LENGTH} characters`
  }
  if (name === '.' || name === '..') return `${label} name is not allowed`
  if (FORBIDDEN_CHARACTERS.test(name)) {
    return `${label} name must not contain any of / \\ : * ? " < > |`
  }
  if (hasControlCharacter(name)) return `${label} name must not contain control characters`
  return null
}

export function validateFolderName(raw) {
  return validateName(raw, 'Folder')
}
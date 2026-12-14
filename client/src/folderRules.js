export const MAX_FOLDER_NAME_LENGTH = 255

const FORBIDDEN_CHARACTERS = /[\\/:*?"<>|]/

function hasControlCharacter(value) {
  for (const ch of value) {
    const code = ch.codePointAt(0)
    if (code <= 0x1f || (code >= 0x7f && code <= 0x9f)) return true
  }
  return false
}

// Vraca error poruke ili null za imena koja su ok
export function validateFolderName(raw) {
  const name = raw.trim()
  if (name === '') return 'Folder name must not be empty'
  if ([...name].length > MAX_FOLDER_NAME_LENGTH) {
    return `Folder name must be at most ${MAX_FOLDER_NAME_LENGTH} characters`
  }
  if (name === '.' || name === '..') return 'Folder name is not allowed'
  if (FORBIDDEN_CHARACTERS.test(name)) {
    return 'Folder name must not contain any of / \\ : * ? " < > |'
  }
  if (hasControlCharacter(name)) return 'Folder name must not contain control characters'
  return null
}
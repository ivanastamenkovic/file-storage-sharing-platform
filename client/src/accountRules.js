const MAX_NAME_LENGTH = 100
const MAX_EMAIL_LENGTH = 254

const EMAIL_PATTERN = /^[a-z0-9_%+'-]+(\.[a-z0-9_%+'-]+)*@[a-z0-9-]+(\.[a-z0-9-]+)+$/

export function validatePersonName(value, label) {
  const name = value.trim()
  if (name === '') return `${label} is required`
  if ([...name].length > MAX_NAME_LENGTH) return `${label} can have at most ${MAX_NAME_LENGTH} characters`
  return null
}

export function validateEmail(value) {
  const email = value.trim().toLowerCase()
  if (email === '') return 'Email is required'
  if ([...email].length > MAX_EMAIL_LENGTH) return `Email can have at most ${MAX_EMAIL_LENGTH} characters`
  if (!EMAIL_PATTERN.test(email)) return 'Email is not valid'
  return null
}
const COOKIE_NAME = 'paseto_token'
let memoryToken: string | null = null

export function setAuthToken(token: string | null, maxAgeSeconds = 60 * 60) {
  memoryToken = token

  if (typeof document === 'undefined') return

  if (!token) {
    document.cookie = `${COOKIE_NAME}=; Max-Age=0; Path=/; SameSite=Strict`
    return
  }

  const secure = window.location.protocol === 'https:' ? '; Secure' : ''
  document.cookie = `${COOKIE_NAME}=${encodeURIComponent(token)}; Max-Age=${maxAgeSeconds}; Path=/; SameSite=Strict${secure}`
}

export function getAuthToken(): string | null {
  if (memoryToken) return memoryToken
  if (typeof document === 'undefined') return null

  const match = document.cookie.split('; ').find((row) => row.startsWith(`${COOKIE_NAME}=`))

  return match ? decodeURIComponent(match.split('=').slice(1).join('=')) : null
}

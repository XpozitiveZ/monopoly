import { reactive, readonly } from 'vue'
import * as api from '@/mocks/api'

const state = reactive({ user: null, ready: false })

export const auth = readonly(state)

export async function beginOAuth(provider, imports, next) {
  if (!api.apiBase) throw new Error('Вход через сервисы доступен в сетевой версии.')
  const link = !imports
  const result = await api.request('/auth/oauth/' + provider + '/start', {
    link,
    imports: imports || {},
  })
  if (!link) sessionStorage.setItem('oauth-next', next || '/games')
  location.assign(result.url)
}

export function afterOAuth() {
  const next = sessionStorage.getItem('oauth-next')
  sessionStorage.removeItem('oauth-next')
  return next && /^\/(?![/\\])/.test(next) && !next.includes('\\') ? next : '/games'
}

export async function initAuth() {
  try {
    state.user = await api.getSession()
  } catch (error) {
    console.error('Не удалось проверить сессию', error)
    state.user =
      api.apiBase &&
      location.pathname.startsWith('/game/') &&
      (!error.status || error.status >= 500)
        ? api.offlineUser()
        : null
  }
  state.ready = true
}

export async function signIn(credentials) {
  state.user = await api.login(credentials)
  return state.user
}

export async function signUp(data) {
  state.user = await api.register(data)
  return state.user
}

export async function signOut() {
  await api.logout()
  state.user = null
}

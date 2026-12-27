import { ref } from 'vue'
import { request } from '@/mocks/api'
import { auth } from './auth'

export const conversations = ref([])
export const alerts = ref([])
let alertRevision = 0
export async function refreshAlerts() {
  const version = ++alertRevision
  const id = auth.user?.id
  const items = id ? await request('/notifications') : []
  if (version === alertRevision && id === auth.user?.id) alerts.value = items
}

export function invitation(text) {
  const prefix = location.origin + '/games?invite='
  if (!text.startsWith(prefix)) return null
  const invite = text.slice(prefix.length)
  return /^[A-Za-z0-9]+$/.test(invite) ? { name: 'games', query: { invite } } : null
}
let revision = 0
export async function refreshInbox() {
  const version = ++revision
  const id = auth.user?.id
  const items = id ? await request('/messages') : []
  if (version === revision && id === auth.user?.id) conversations.value = items
}

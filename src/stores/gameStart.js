import { watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { apiBase } from '@/mocks/api'
import { auth } from './auth'

// Keep this independent of the lobby and its chat request. A missed start
// can also be recovered on a different page or after reloading the tab.
export function useGameStart() {
  if (!apiBase) return
  const router = useRouter()
  const route = useRoute()
  const opened = new Map()

  watch(
    [() => auth.user?.id, () => route.fullPath],
    ([userId], _, cleanup) => {
      if (!userId || !route.name) return
      const key = 'last-table:' + apiBase + ':' + userId
      if (route.name === 'game') {
        opened.set(key, route.params.roomId)
        try {
          sessionStorage.setItem(key, route.params.roomId)
        } catch {
          /* Memory still covers in-app navigation. */
        }
        return
      }

      let pending = false
      const controller = new AbortController()
      async function check() {
        if (pending || controller.signal.aborted) return
        pending = true
        try {
          const sent = Date.now()
          const response = await fetch(apiBase + '/rooms/recent-start', {
            credentials: 'include',
            cache: 'no-store',
            signal: AbortSignal.any([controller.signal, AbortSignal.timeout(4000)]),
          })
          if (response.status !== 200) return
          const { roomId, remainingMs } = await response.json()
          if (!roomId || controller.signal.aborted || Date.now() - sent >= remainingMs) return
          if (opened.get(key) === roomId) return
          try {
            if (sessionStorage.getItem(key) === roomId) return
          } catch {
            /* Storage may be disabled. */
          }
          await router.push({ name: 'game', params: { roomId } })
        } catch {
          // A temporary disconnect must not interrupt the current screen.
        } finally {
          pending = false
        }
      }

      const timer = setInterval(check, 2500)
      window.addEventListener('online', check)
      document.addEventListener('visibilitychange', check)
      cleanup(() => {
        controller.abort()
        clearInterval(timer)
        window.removeEventListener('online', check)
        document.removeEventListener('visibilitychange', check)
      })
      check()
    },
    { immediate: true },
  )
}

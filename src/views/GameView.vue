<script setup>
import { onMounted, ref, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { auth } from '@/stores/auth'
import { apiBase, request } from '@/mocks/api'
import { cached } from '@/stores/onlineTable'
import GameLayout from '@/layouts/GameLayout.vue'
import { shallowRef } from 'vue'
const id = useRoute().params.roomId
const key = apiBase + ':' + auth.user.id + ':' + id
const initial = shallowRef(null)
const error = ref('')
let retry,
  disposed = false
async function load() {
  try {
    const state = await request('/tables/' + encodeURIComponent(id) + '?watch=1')
    if ((state.accountId ?? state.players[state.self]?.userId) !== auth.user?.id) {
      error.value = 'Сменился аккаунт. Обновите страницу.'
      return
    }
    initial.value = state
  } catch (e) {
    error.value = e.message
    if (!e.status || e.status >= 500) {
      initial.value = await cached(key).catch(() => null)
      if (!initial.value && !disposed) retry = setTimeout(load, 3000)
    }
  }
}
onMounted(() => {
  if (apiBase) load()
})
onUnmounted(() => {
  disposed = true
  clearTimeout(retry)
})
</script>
<template>
  <GameLayout v-if="!apiBase || initial" :initial="initial" :cache-key="key" />
  <div v-else class="block">
    {{ error || 'Подключение к игре…' }} <RouterLink to="/games">Поиск игр</RouterLink>
  </div>
</template>

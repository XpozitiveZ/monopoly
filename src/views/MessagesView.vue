<script setup>
import PlayerSearch from '@/components/PlayerSearch.vue'
import { auth } from '@/stores/auth'
import { computed, ref, watch, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { apiBase, request } from '@/mocks/api'
import { conversations, refreshInbox, refreshAlerts } from '@/stores/inbox'
const route = useRoute(),
  router = useRouter()
const nick = computed(() => route.params.nick)
const searchError = ref('')
const selfWarning = 'Нельзя отправить сообщение самому себе.'
const isSelf = (name) => !!name && name.trim().toLowerCase() === auth.user?.nick?.toLowerCase()
const text = ref(''),
  messages = ref([]),
  error = ref(''),
  history = ref(null)
const busy = ref(false)
const path = computed(() => '/messages/' + encodeURIComponent(nick.value))
let revision = 0
function open(name) {
  if (isSelf(name)) {
    searchError.value = selfWarning
    return
  }
  searchError.value = ''
  router.push({ name: 'messages', params: { nick: name } })
}
async function load() {
  if (!apiBase || !nick.value || isSelf(nick.value)) return
  const id = ++revision,
    url = path.value
  try {
    const items = await request(url)
    if (id !== revision) return
    const last = items.at(-1)
    if (last && last.id !== messages.value.at(-1)?.id) {
      const pane = history.value
      const follow =
        !messages.value.length ||
        last.mine ||
        !pane ||
        pane.scrollHeight - pane.scrollTop - pane.clientHeight < 45
      messages.value = items
      await nextTick()
      if (follow && pane) pane.scrollTop = pane.scrollHeight
    }
    if (
      last &&
      !document.hidden &&
      conversations.value.some((c) => c.nick === nick.value && c.unread)
    ) {
      await request(url + '/read', { through: last.id })
      await Promise.all([refreshInbox(), refreshAlerts()])
    }
  } catch (e) {
    if (id === revision) error.value = e.message
  }
}
watch(
  nick,
  (_, old, cleanup) => {
    revision++
    searchError.value = ''
    messages.value = []
    error.value = ''
    text.value = ''
    load()
    const timer = setInterval(load, 3000)
    cleanup(() => {
      clearInterval(timer)
      revision++
    })
  },
  { immediate: true },
)
async function send() {
  if (!text.value.trim() || busy.value) return
  const url = path.value
  busy.value = true
  error.value = ''
  try {
    await request(url, { text: text.value.trim() })
    if (url === path.value) text.value = ''
    await Promise.all([load(), refreshInbox()])
  } catch (e) {
    if (url === path.value) error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="widther messages">
    <aside class="block">
      <h2 class="title title-3">Сообщения</h2>
      <div class="recipient">
        <PlayerSearch label="Ник получателя" @search="open" @edit="searchError = ''" />
        <p v-if="searchError" class="warning" role="alert">{{ searchError }}</p>
      </div>
      <p v-if="!conversations.length" class="quiet">Здесь появятся ваши диалоги</p>
      <RouterLink
        v-for="c in conversations"
        :key="c.nick"
        class="peer"
        :to="{ name: 'messages', params: { nick: c.nick } }"
      >
        <b v-if="c.unread">{{ c.unread }}</b
        >{{ c.nick }}<small>{{ c.text }}</small>
      </RouterLink>
    </aside>
    <div class="block">
      <p v-if="isSelf(nick)" class="warning" role="alert">{{ selfWarning }}</p>
      <p v-else-if="!nick || !apiBase" class="quiet">
        {{ apiBase ? 'Выберите диалог или введите ник.' : 'Сообщения доступны в сетевой игре.' }}
      </p>
      <template v-else>
        <h3 class="title title-3">
          <RouterLink :to="{ name: 'profile', params: { username: nick } }">{{ nick }}</RouterLink>
        </h3>
        <div class="thread" ref="history" aria-live="polite">
          <div class="quiet" v-if="!messages.length && !error">Начните разговор с {{ nick }}</div>
          <p v-for="m in messages" :key="m.id" :class="{ mine: m.mine }">
            {{ m.text }}
            <small>{{
              new Date(m.sentAt).toLocaleString('ru-RU', {
                day: 'numeric',
                month: 'short',
                hour: '2-digit',
                minute: '2-digit',
              })
            }}</small>
          </p>
        </div>
        <form class="compose" @submit.prevent="send">
          <input
            v-model="text"
            maxlength="1000"
            placeholder="Введите сообщение"
            aria-label="Сообщение"
            :disabled="busy"
          />
          <button class="btn btn-ok" :disabled="busy || !text.trim()">Отправить</button>
        </form>
        <p v-if="error" class="warning" role="alert">{{ error }}</p>
      </template>
    </div>
  </div>
</template>
<style scoped>
.messages .block {
  min-width: 0;
  overflow: hidden;
  border-radius: 9px;
}
.messages .block > .title {
  padding: 20px;
  margin: 0;
}
.messages .block > .title a,
.messages .peer {
  text-decoration: none;
  border-bottom: 0;
}
.recipient {
  padding: 0 20px 20px;
}
.quiet {
  color: var(--color-font-2);
  text-align: center;
  padding: 32px 20px;
  margin: 0;
  font-size: 15px;
}
.warning {
  margin: 0;
  padding: 16px 20px;
  color: #da4553;
  font-size: 14px;
}
.recipient .warning {
  padding: 10px 0 0;
}
.compose {
  padding: 16px 20px 20px;
  border-top: 1px solid var(--color-border-1);
  margin: 0;
}
.compose input {
  padding: 0 12px;
  border: 1px solid #aab2bd66;
  border-radius: 7px;
  background: var(--color-block-bg);
  color: inherit;
  font: inherit;
  height: 40px;
  box-sizing: border-box;
}
.compose input:focus {
  outline: 0;
  border-color: #3bafda;
  box-shadow: 0 0 0 3px #3bafda16;
}
.compose button {
  border-radius: 7px;
  height: 40px;
}
.peer:hover {
  background: #3bafda12;
}
.peer b {
  background: #3bafda;
  color: white;
  border-radius: 15px;
  padding: 2px 7px;
  font-size: 12px;
}
.thread {
  border-top: 1px solid var(--color-border-1);
  scrollbar-width: thin;
}
.thread p {
  line-height: 1.45;
  margin-top: 10px;
}
.thread small {
  text-align: right;
  font-size: 11px;
}

.messages {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 2fr);
  gap: 20px;
  align-items: start;
}
.compose {
  display: flex;
  gap: 8px;
}
.compose input {
  flex: 1;
  min-width: 0;
}
.peer {
  display: block;
  border-top: 1px solid var(--color-border-1);
  padding: 12px 20px;
  overflow-wrap: anywhere;
}
.peer b {
  float: right;
}
.peer small {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.peer.router-link-active,
.thread .mine {
  background: #3bafda22;
  margin-left: auto;
}
.thread {
  height: min(50vh, 460px);
  overflow: auto;
  padding: 0 20px;
}
.thread p {
  width: fit-content;
  max-width: 85%;
  overflow-wrap: anywhere;
  background: #aab2bd20;
  padding: 8px 13px;
  border-radius: 10px;
  margin-bottom: 8px;
}
small {
  display: block;
  color: var(--color-font-2);
  margin-top: 5px;
}
@media (max-width: 720px) {
  .messages {
    grid-template-columns: minmax(0, 1fr);
  }
  .messages aside.block {
    max-height: 225px;
    overflow: auto;
  }
  .messages .thread {
    height: clamp(150px, calc(100dvh - 555px), 420px);
  }
  .messages .block {
    margin-bottom: 0;
  }
}
</style>

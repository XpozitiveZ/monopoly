<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import defaultAvatar from '@/assets/images/default_avatar.png'
import { auth } from '@/stores/auth'
import { refreshAlerts } from '@/stores/inbox'
import { getProfile, removeFriend, respondToRequest } from '@/mocks/api'

const route = useRoute()
const owner = ref(null)
const ownList = computed(() => owner.value?.id != null && owner.value.id === auth.user?.id)
const removed = ref(new Set())
const pending = ref(new Set())
const loading = ref(true)
const error = ref('')
const removalDialog = ref(null)
const selectedFriend = ref('')
const requestsOpen = ref(true)
const groups = computed(() => [
  { direction: 'incoming', title: 'Входящие', people: owner.value?.incoming ?? [] },
  { direction: 'outgoing', title: 'Исходящие', people: owner.value?.outgoing ?? [] },
])
const requestCount = computed(() => groups.value.reduce((n, group) => n + group.people.length, 0))

watch(
  () => route.params.username || auth.user?.nick,
  async (nick, _previous, onCleanup) => {
    let stale = false
    onCleanup(() => {
      stale = true
    })
    owner.value = null
    removed.value.clear()
    error.value = ''
    loading.value = true
    try {
      const result = nick ? await getProfile(nick) : null
      if (!stale) owner.value = result
    } finally {
      if (!stale) loading.value = false
    }
  },
  { immediate: true },
)

function askRemoval(nick) {
  selectedFriend.value = nick
  removalDialog.value.showModal()
}

async function respond(nick, direction, accept = false) {
  const current = owner.value
  if (!ownList.value || pending.value.has(nick)) return
  pending.value.add(nick)
  error.value = ''
  try {
    await respondToRequest(nick, direction, accept)
    refreshAlerts().catch(() => {})
    const updated = await getProfile(current.nick)
    if (owner.value === current) {
      owner.value = updated
      removed.value.clear()
    }
  } catch (cause) {
    if (owner.value === current) error.value = cause.message
  } finally {
    pending.value.delete(nick)
  }
}

async function confirmRemoval() {
  const nick = selectedFriend.value
  const listOwner = owner.value
  removalDialog.value.close()
  if (!ownList.value || pending.value.has(nick)) return

  error.value = ''
  pending.value.add(nick)
  try {
    await removeFriend(nick)
    if (owner.value === listOwner) removed.value.add(nick)
  } catch (cause) {
    if (owner.value === listOwner) error.value = cause.message || 'Не удалось удалить друга.'
  } finally {
    pending.value.delete(nick)
  }
}
</script>

<template>
  <div class="widther friends">
    <div class="block">
      <div v-if="owner" class="title friends-title title-2">
        <RouterLink class="title-nick" :to="{ name: 'profile', params: { username: owner.nick } }">
          {{ owner.nick }}
        </RouterLink>
        <span class="friends-title-divider" aria-hidden="true"> / </span>
        Друзья<span class="title-counter">{{ owner.friends.length - removed.size }}</span>
        <button
          v-if="ownList"
          class="requests-toggle"
          type="button"
          aria-controls="friend-requests"
          :aria-expanded="requestsOpen"
          :aria-label="requestsOpen ? 'Свернуть заявки' : 'Показать заявки'"
          :title="requestsOpen ? 'Свернуть заявки' : 'Показать заявки'"
          @click="requestsOpen = !requestsOpen"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M8 6h13M8 12h13M8 18h13M3 6h.5M3 12h.5M3 18h.5" />
          </svg>
          <span v-if="requestCount">{{ requestCount }}</span>
        </button>
      </div>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-if="loading" role="status">Загрузка друзей…</p>
      <p v-else-if="!owner" class="emptylistmessage">Пользователь не найден.</p>
      <div
        v-else
        class="friends-body paragraph"
        :class="{ 'with-requests': ownList && requestsOpen }"
      >
        <p v-if="!owner.friends.length" class="emptylistmessage">
          {{ ownList ? 'У вас нет друзей.' : 'У этого пользователя нет друзей.' }}
        </p>
        <div v-else class="friends-list">
          <div v-for="friend in owner.friends" :key="friend.nick" class="friends-list-one">
            <RouterLink
              :to="{ name: 'profile', params: { username: friend.nick } }"
              :aria-label="friend.nick"
              class="friends-list-one-avatar"
              :style="{ backgroundImage: `url('${friend.avatar || defaultAvatar}')` }"
            />
            <div class="friends-list-one-info">
              <div class="friends-list-one-info-nick">
                <RouterLink :to="{ name: 'profile', params: { username: friend.nick } }">{{
                  friend.nick
                }}</RouterLink>
                <span
                  v-if="friend.online"
                  class="friend-online"
                  role="img"
                  aria-label="В сети"
                ></span>
              </div>
              <p v-if="removed.has(friend.nick)" class="friend-status" role="status">
                Дружба разорвана.
              </p>
              <button
                v-else-if="ownList"
                class="button button-small button-grapefruit friend-remove"
                type="button"
                :disabled="pending.has(friend.nick)"
                @click="askRemoval(friend.nick)"
              >
                Удалить
              </button>
            </div>
          </div>
        </div>
        <aside
          v-if="ownList"
          v-show="requestsOpen"
          id="friend-requests"
          aria-label="Заявки в друзья"
        >
          <section v-for="group in groups" :key="group.direction" class="request-group">
            <h2>
              {{ group.title }} <span>{{ group.people.length }}</span>
            </h2>
            <p v-if="!group.people.length">Нет заявок</p>
            <div v-for="person in group.people" :key="person.nick" class="request-row">
              <RouterLink
                :to="{ name: 'profile', params: { username: person.nick } }"
                :title="person.nick"
                >{{ person.nick }}</RouterLink
              >
              <button
                v-if="group.direction === 'incoming'"
                type="button"
                class="accept"
                :aria-label="'Принять заявку от ' + person.nick"
                title="Принять"
                :disabled="pending.size > 0"
                @click="respond(person.nick, group.direction, true)"
              >
                <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12 5 5L20 7" /></svg>
              </button>
              <button
                type="button"
                class="reject"
                :aria-label="
                  (group.direction === 'incoming'
                    ? 'Отклонить заявку от '
                    : 'Отменить заявку для ') + person.nick
                "
                :title="group.direction === 'incoming' ? 'Отклонить' : 'Отменить заявку'"
                :disabled="pending.size > 0"
                @click="respond(person.nick, group.direction)"
              >
                <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg>
              </button>
            </div>
          </section>
        </aside>
      </div>
    </div>
    <dialog ref="removalDialog" class="friend-removal-dialog" aria-labelledby="remove-friend-title">
      <h2 id="remove-friend-title">Удалить из друзей?</h2>
      <p>
        Вы хотите удалить из друзей игрока <strong>{{ selectedFriend }}</strong
        >?
      </p>
      <form method="dialog">
        <button class="button button-grapefruit" type="button" @click="confirmRemoval">
          Удалить
        </button>
        <button class="button" type="submit" autofocus>Отмена</button>
      </form>
    </dialog>
  </div>
</template>

<style scoped>
.friends-title {
  display: flex;
  align-items: center;
  min-height: 34px;
}
.title-nick,
.request-row a {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}
.friends-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 20px;
}
.friends-body.with-requests {
  grid-template-columns: minmax(0, 1fr) 286px;
}
#friend-requests {
  padding: 8px 0 8px 20px;
  border-left: 1px solid var(--color-border-1);
}
.request-group + .request-group {
  border-top: 1px solid var(--color-border-1);
  margin-top: 16px;
  padding-top: 16px;
}
.request-group h2 {
  font-size: 16px;
  font-weight: 600;
  margin: 0 0 8px;
}
.request-group h2 span,
.request-group p {
  font-size: 13px;
  font-weight: 400;
  color: var(--color-font-2);
}
.request-group h2 span {
  margin-left: 4px;
}
.request-group p {
  margin: 0;
}
.requests-toggle,
.request-row button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  cursor: pointer;
  height: 30px;
  width: 30px;
  padding: 0;
  border: none;
  border-radius: 5px;
  color: white;
  transition: background-color 0.15s;
}
.requests-toggle {
  margin-left: auto;
  padding: 0 8px;
  gap: 6px;
  width: auto;
  height: 34px;
  background: #aab2bd26;
  color: var(--color-font);
  font-size: 14px;
}
.requests-toggle[aria-expanded='true'],
.requests-toggle:hover {
  background: #3bafda20;
  color: var(--color-link-font);
}
.requests-toggle svg,
.request-row svg {
  width: 18px;
  height: 18px;
  stroke: currentColor;
  stroke-width: 2.5;
  stroke-linecap: round;
  stroke-linejoin: round;
  fill: none;
}
.request-row .accept {
  background: #8cc152;
}
.request-row .accept:hover {
  background: #76a640;
}
.request-row .reject {
  background: #ed5564;
}
.request-row .reject:hover {
  background: #da4553;
}
.request-row button:disabled {
  opacity: 0.6;
  cursor: wait;
}
.request-row {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 5px 0;
}
.request-row a {
  margin-right: auto;
}
.friends-title-divider {
  padding: 0 10px;
}
@media (hover: hover) and (pointer: fine) {
  .friend-remove {
    opacity: 0;
    transform: translateY(6px);
    pointer-events: none;
    transition:
      opacity 150ms ease,
      transform 150ms ease;
  }
  .friends-list-one-info:hover .friend-remove,
  .friend-remove:focus-visible {
    opacity: 1;
    transform: translateY(0);
    pointer-events: auto;
  }
}
@media (prefers-reduced-motion: reduce) {
  .friend-remove {
    transition: none;
  }
}
dialog.friend-removal-dialog {
  position: fixed;
  inset: 0;
  margin: auto;
  padding: 24px;
  width: min(420px, calc(100% - 32px));
  height: fit-content;
  max-height: calc(100dvh - 32px);
  overflow: auto;
  overflow-wrap: anywhere;
  border: none;
  border-radius: 10px;
  background: var(--color-block-bg);
  box-shadow: 0 16px 48px #0004;
  color: var(--color-font);
}
.friend-removal-dialog h2 {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
}
.friend-removal-dialog p {
  margin: 12px 0 22px;
  line-height: 1.5;
}
.friend-removal-dialog form {
  display: flex;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 10px;
}
.friend-removal-dialog::backdrop {
  background: rgb(0 0 0 / 55%);
}
.friend-status {
  margin: 4px 0 0;
}
.friend-online {
  display: inline-block;
  margin-left: 7px;
  border-radius: 100%;
  width: 7px;
  height: 7px;
  background: #8cc152;
  vertical-align: 3px;
}
@media (max-width: 700px) {
  .friends-body.with-requests {
    grid-template-columns: minmax(0, 1fr);
  }
  #friend-requests {
    grid-row: 1;
    border-left: 0;
    border-bottom: 1px solid var(--color-border-1);
    padding: 0 0 16px;
  }
  .request-row button {
    width: 36px;
    height: 36px;
  }
}
</style>

<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { auth } from '@/stores/auth'
import { getProfile, request } from '@/mocks/api'

const props = defineProps({ url: { type: String, required: true } })
const input = ref(null)
const status = ref('')
let timer
const friends = ref([])
const recipient = ref('')
const sending = ref(false)
const hint = ref('')
onMounted(async () => {
  try {
    friends.value = (await getProfile(auth.user.nick))?.friends ?? []
  } catch {
    hint.value = 'Не удалось загрузить друзей. Ссылку можно скопировать.'
  }
})
async function inviteFriend() {
  if (!recipient.value || sending.value) return
  sending.value = true
  try {
    await request('/messages/' + encodeURIComponent(recipient.value), { text: props.url })
    hint.value = 'Приглашение отправлено: ' + recipient.value
  } catch (e) {
    hint.value = e.message
  } finally {
    sending.value = false
  }
}

async function copy() {
  clearTimeout(timer)
  try {
    await navigator.clipboard.writeText(props.url)
    status.value = 'copied'
  } catch {
    input.value?.focus()
    input.value?.select()
    status.value = 'manual'
  }
  timer = setTimeout(() => (status.value = ''), 3000)
}
onUnmounted(() => clearTimeout(timer))
</script>

<template>
  <section class="invite" aria-label="Приглашение в игру">
    <label for="invite-url">
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <rect x="5" y="10" width="14" height="11" rx="3" />
        <path d="M8 10V7a4 4 0 1 1 8 0v3m-4 4v3" />
      </svg>
      Приватная игра
    </label>
    <p>Друзья увидят игру в поиске. Остальные смогут войти по ссылке.</p>
    <div class="invite-row">
      <input
        id="invite-url"
        ref="input"
        readonly
        :value="url"
        aria-label="Ссылка на игру"
        @click="$event.target.select()"
      />
      <button type="button" :class="{ copied: status === 'copied' }" @click="copy">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path v-if="status === 'copied'" d="m4 12 5 5L20 6" />
          <template v-else>
            <rect x="8" y="8" width="13" height="13" rx="3" />
            <path d="M15 5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2" />
          </template>
        </svg>
        <span aria-live="polite">{{ status === 'copied' ? 'Скопировано' : 'Копировать' }}</span>
      </button>
    </div>
    <p v-if="status === 'manual'" role="status">Ссылка выделена. Скопируйте её вручную.</p>
    <div v-if="friends.length" class="invite-row">
      <select v-model="recipient" aria-label="Пригласить друга" :disabled="sending">
        <option value="">Выберите друга</option>
        <option v-for="f in friends" :key="f.id" :value="f.nick">{{ f.nick }}</option>
      </select>
      <button type="button" :disabled="!recipient || sending" @click="inviteFriend">
        Пригласить
      </button>
    </div>
    <p v-if="hint" role="status">{{ hint }}</p>
  </section>
</template>

<style scoped>
.invite {
  margin: 0 20px 16px;
  padding: 14px 16px 16px;
  border: 1px solid #3bafda40;
  border-radius: 8px;
  background: #3bafda0d;
  color: var(--color-font);
}
.invite label,
.invite button,
.invite-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
}
.invite svg {
  width: 18px;
  height: 18px;
  fill: none;
  stroke: currentColor;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.invite label svg {
  color: #3bafda;
}
.invite p {
  margin: 5px 0 12px;
  font-size: 13px;
  line-height: 1.45;
}
.invite-row {
  flex-wrap: wrap;
}
.invite-row + .invite-row {
  margin-top: 8px;
}
.invite button:disabled {
  opacity: 0.55;
  cursor: default;
}
.invite input,
.invite select {
  flex: 1 1 220px;
  min-width: 0;
  height: 36px;
  padding: 0 10px;
  border: 1px solid #aab2bd66;
  background: var(--color-block-bg);
  color: inherit;
  border-radius: 5px;
  font-size: 13px;
  text-overflow: ellipsis;
}
.invite button {
  height: 36px;
  min-width: 145px;
  justify-content: center;
  padding: 0 12px;
  border: 0;
  border-radius: 5px;
  color: white;
  background: #2585ab;
  cursor: pointer;
  transition: background 0.15s;
}
.invite button:hover {
  background: #1d7092;
}
.invite button.copied {
  background: #25846b;
}
</style>

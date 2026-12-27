<script setup>
import { computed, ref } from 'vue'
import { alerts, invitation, refreshAlerts } from '@/stores/inbox'

const unread = computed(() => alerts.value.reduce((n, a) => n + a.count, 0))
const panel = ref(null)
const failed = ref(false)
const items = computed(() =>
  alerts.value.map((a) => {
    if (a.kind === 'game')
      return {
        title: 'Игра уже началась',
        label: 'Вернуться на поле',
        to: { name: 'game', params: { roomId: a.roomId } },
      }
    if (a.kind === 'friend')
      return {
        title: a.nick,
        label: 'Заявка в друзья',
        to: '/friends',
      }
    const invite = invitation(a.text)
    return {
      title: a.nick + (a.count > 1 ? ' · ' + a.count : ''),
      label: invite ? 'Приглашение в игру' : a.text,
      to: invite || { name: 'messages', params: { nick: a.nick } },
    }
  }),
)
async function update(event) {
  if (event.newState !== 'open') return
  failed.value = false
  try {
    await refreshAlerts()
  } catch {
    failed.value = true
  }
}
</script>

<template>
  <button
    type="button"
    class="bell"
    popovertarget="pending-alerts"
    :aria-label="'Уведомления: ' + unread"
    title="Уведомления"
  >
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path
        d="M18 9a6 6 0 0 0-12 0c0 6-3 6-3 8a1 1 0 0 0 1 1h16a1 1 0 0 0 1-1c0-2-3-2-3-8ZM10 21a3 3 0 0 0 4 0M12 2v1"
      />
    </svg>
    <span v-if="unread">{{ unread }}</span>
  </button>
  <section id="pending-alerts" ref="panel" popover aria-label="Уведомления" @toggle="update">
    <h3>
      Уведомления<button
        type="button"
        class="dismiss"
        aria-label="Закрыть уведомления"
        @click="panel.hidePopover()"
      >
        ×
      </button>
    </h3>
    <p v-if="failed">Не удалось обновить уведомления.</p>
    <p v-else-if="!unread">Новых уведомлений нет</p>
    <RouterLink
      v-for="item in items"
      :key="JSON.stringify(item.to) + item.title"
      :to="item.to"
      @click="panel.hidePopover()"
    >
      <strong>{{ item.title }}</strong>
      <small>{{ item.label }}</small>
    </RouterLink>
  </section>
</template>

<style scoped>
.bell {
  background: none;
  border: 0;
  cursor: pointer;
  position: relative;
  color: #929ba7;
  width: 34px;
  padding: 6px;
  display: flex;
}
.bell:hover {
  color: #25b4ef;
}
.bell svg {
  width: 24px;
  height: 24px;
  flex: none;
}
.bell span {
  position: absolute;
  right: -5px;
  top: -2px;
  padding: 0 4px;
  min-width: 17px;
  font: bold 11px/17px sans-serif;
  color: white;
  background: #ed5057;
  border-radius: 12px;
}
#pending-alerts {
  position: fixed;
  inset: 0 0 0 auto;
  margin: 0;
  width: min(360px, 92vw);
  height: 100dvh;
  max-height: 100dvh;
  box-sizing: border-box;
  overflow: auto;
  background: var(--color-block-bg, #fff);
  color: #535e6c;
  border: 0;
  padding: 0;
  border-radius: 0;
  box-shadow: 0 8px 36px #17263833;
}
h3,
p,
a {
  display: block;
  padding: 14px 18px;
  margin: 0;
  font-size: 15px;
  text-align: left;
}
a {
  border-top: 1px solid #eef0f3;
  text-decoration: none;
}
a:hover,
a:focus-visible {
  background: #f3f9ff;
}
strong,
small {
  display: block;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
small,
p {
  color: #737e8b;
  font-size: 14px;
  margin-top: 3px;
}

#pending-alerts:popover-open {
  animation: slide-in 0.2s ease-out;
}
#pending-alerts::backdrop {
  background: #1623381a;
}
#pending-alerts h3 {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 20px;
  font-weight: 400;
  padding: 20px;
  position: sticky;
  top: 0;
  background: inherit;
}
#pending-alerts a {
  padding: 16px 20px;
  border-bottom: none;
  box-shadow: none;
}
.dismiss {
  border: 0;
  background: transparent;
  color: #929ba7;
  cursor: pointer;
  font-size: 26px;
  line-height: 1;
}
@keyframes slide-in {
  from {
    transform: translateX(100%);
    opacity: 0;
  }
}
@media (prefers-reduced-motion: reduce) {
  #pending-alerts:popover-open {
    animation: none;
  }
}
</style>

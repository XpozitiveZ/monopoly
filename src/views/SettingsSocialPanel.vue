<script setup>
import { ref, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { apiBase, request } from '@/mocks/api'
import { beginOAuth } from '@/stores/auth'
import { providers } from '@/assets/social/providers'

const linked = ref([])
const busy = ref(true)
const status = ref(
  {
    linked: 'Сервис привязан.',
    cancelled: 'Привязка отменена.',
    conflict: 'Этот способ входа уже используется. Проверьте привязки.',
    expired: 'Сессия истекла. Повторите вход.',
    failed: 'Не удалось привязать сервис.',
  }[useRoute().query.oauth] || '',
)
onMounted(async () => {
  try {
    if (apiBase) linked.value = await request('/account/identities')
  } catch (e) {
    status.value = e.message
  } finally {
    busy.value = false
  }
})
async function change(provider) {
  if (busy.value) return
  busy.value = true
  status.value = ''
  try {
    if (!linked.value.includes(provider.id)) {
      await beginOAuth(provider.id)
      return
    }
    await request('/account/identities/' + provider.id, undefined, 'DELETE')
    linked.value = linked.value.filter((id) => id !== provider.id)
    status.value = provider.name + ' отвязан.'
  } catch (e) {
    status.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="processing-default">
    <h2 class="title title-2 title-noblock">Привязанные сервисы</h2>
    <div v-if="status" role="status" class="block feedback">{{ status }}</div>
    <div class="services">
      <article
        v-for="provider in providers"
        :key="provider.name"
        class="block service"
        :style="{ '--brand': provider.color }"
      >
        <span class="logo"><img :src="provider.icon" width="30" height="30" alt="" /></span>
        <div>
          <h3>{{ provider.name }}</h3>
          <small>{{ linked.includes(provider.id) ? 'Привязан' : 'Не привязан' }}</small>
        </div>
        <button
          type="button"
          :disabled="busy"
          :aria-label="(linked.includes(provider.id) ? 'Отвязать ' : 'Привязать ') + provider.name"
          @click="change(provider)"
        >
          {{ linked.includes(provider.id) ? 'Отвязать' : 'Привязать' }}
        </button>
      </article>
    </div>
  </section>
</template>

<style scoped>
.feedback {
  padding: 14px 18px;
}
.services {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
  align-items: start;
}
.service {
  display: grid;
  grid-template-columns: auto 1fr auto;
  align-items: center;
  gap: 12px;
  margin: 0;
  padding: 18px;
}
.service:last-child {
  grid-column: 1/-1;
}
.logo {
  display: grid;
  place-items: center;
  width: 48px;
  height: 48px;
  border-radius: 12px;
  background: color-mix(in srgb, var(--brand) 9%, transparent);
}
img {
  object-fit: contain;
}
h3 {
  font-size: 17px;
  font-weight: 600;
  margin: 0 0 3px;
}
small,
p {
  color: var(--color-font-2);
  font-size: 13px;
}
p {
  grid-column: 1/-1;
  margin: 0;
}
button {
  background: color-mix(in srgb, var(--brand) 9%, transparent);
  color: var(--color-font);
  border: 1px solid color-mix(in srgb, var(--brand) 25%, transparent);
  border-radius: 6px;
  font: inherit;
  font-size: 14px;
  font-weight: 600;
  padding: 8px 12px;
  cursor: pointer;
  transition:
    background 0.15s,
    border-color 0.15s;
}
button:hover,
button:focus-visible {
  border-color: var(--brand);
  background: color-mix(in srgb, var(--brand) 16%, transparent);
}
@media (max-width: 980px) {
  .services {
    grid-template-columns: 1fr;
  }
}
@media (max-width: 420px) {
  .service {
    padding: 12px;
    gap: 8px;
  }
  .logo {
    width: 38px;
    height: 38px;
  }
  button {
    padding: 7px 8px;
  }
}
</style>

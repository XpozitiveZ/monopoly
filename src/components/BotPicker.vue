<script setup>
import { onMounted, onUnmounted, ref, nextTick } from 'vue'
import { request } from '@/mocks/api'

const props = defineProps({ seat: Number, busy: Boolean })
const emit = defineEmits(['add'])
const trigger = ref(null),
  menu = ref(null),
  models = ref([]),
  error = ref('')
const icons = { deepseek: 'D', openai: 'AI', google: '✦', anthropic: '✳' }
function place() {
  const box = trigger.value.getBoundingClientRect()
  const el = menu.value
  el.style.left =
    Math.max(
      8,
      Math.min(window.innerWidth - el.offsetWidth - 8, box.left + (box.width - el.offsetWidth) / 2),
    ) + 'px'
  el.style.top =
    Math.max(8, Math.min(window.innerHeight - el.offsetHeight - 8, box.bottom + 4)) + 'px'
}
async function toggle() {
  if (menu.value.matches(':popover-open')) {
    menu.value.hidePopover()
    return
  }
  menu.value.showPopover()
  place()
  if (!models.value.length) {
    error.value = ''
    try {
      models.value = await request('/bots/models')
    } catch {
      error.value = 'Не удалось загрузить список ботов.'
    }
  }
  await nextTick()
  if (menu.value?.matches(':popover-open')) {
    place()
    menu.value.querySelector('button:enabled')?.focus({ preventScroll: true })
  }
}
function select(model) {
  menu.value.hidePopover()
  emit('add', { seat: props.seat, modelId: model.id })
}
function close() {
  menu.value?.hidePopover()
}
onMounted(() => {
  window.addEventListener('resize', close)
  window.addEventListener('scroll', close)
})
onUnmounted(() => {
  window.removeEventListener('resize', close)
  window.removeEventListener('scroll', close)
})
</script>
<template>
  <button
    ref="trigger"
    class="add-bot"
    type="button"
    aria-haspopup="dialog"
    :aria-label="'Добавить бота на место ' + (seat + 1)"
    :disabled="busy"
    @click.stop="toggle"
  >
    <span aria-hidden="true">•••</span>ожидание
  </button>
  <Teleport to="body">
    <section
      ref="menu"
      popover="auto"
      role="dialog"
      aria-label="Выбор бота"
      class="bot-picker"
      @click.stop
    >
      <strong>Добавить бота</strong>
      <p v-if="models.some((m) => m.available && m.provider !== 'local')" class="note">
        ИИ получает игровую позицию и адресованные ему сообщения через ApiMira.
      </p>
      <p v-if="!models.length">{{ error || 'Загрузка…' }}</p>
      <template v-for="(model, i) in models" :key="model.id">
        <small v-if="!model.available && models[i - 1]?.available">ApiMira · недоступно</small>
        <button type="button" :disabled="busy || !model.available" @click="select(model)">
          <img v-if="model.provider === 'local'" src="/board/local-bot.svg" alt="" />
          <b v-else :data-provider="model.provider" aria-hidden="true">{{
            icons[model.provider] || model.provider[0]
          }}</b>
          {{ model.name }}
        </button>
      </template>
    </section>
  </Teleport>
</template>
<style scoped>
.note {
  margin: 0 9px 8px;
  font-size: 12px;
  line-height: 1.35;
  color: var(--color-font-2);
}
.add-bot {
  border: none;
  background: none;
  display: flex;
  flex-direction: column;
  align-items: center;
  width: 100%;
  padding: 0;
  gap: 5px;
  cursor: pointer;
  font-size: 13px;
  font-weight: 500;
  line-height: 45px;
  color: var(--color-font-2);
}
.add-bot span {
  display: grid;
  place-items: center;
  box-sizing: border-box;
  font: 34px/1 sans-serif;
  letter-spacing: 3px;
  height: 75px;
}
.add-bot:hover,
.add-bot:focus-visible {
  color: var(--mode-color, #37bc9b);
}
.bot-picker {
  position: fixed;
  inset: auto;
  margin: 0;
  padding: 10px;
  width: min(264px, calc(100vw - 42px));
  max-height: calc(100dvh - 40px);
  overflow: auto;
  border: 1px solid #8794ab40;
  border-radius: 10px;
  box-shadow: 0 10px 32px #0003;
  background: var(--color-block-bg);
  color: var(--color-font);
  font-size: 14px;
}
.bot-picker strong,
.bot-picker small {
  display: block;
  padding: 7px 9px;
}
.bot-picker small {
  border-top: 1px solid #8794ab40;
  margin-top: 6px;
  color: var(--color-font-2);
}
.bot-picker button {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 9px;
  width: 100%;
  color: inherit;
  background: none;
  border: 0;
  border-radius: 6px;
  font: inherit;
  cursor: pointer;
  text-align: left;
}
.bot-picker button:enabled {
  background: #36b29a1a;
}
.bot-picker button:enabled:hover {
  background: #36b29a33;
}
.bot-picker button:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}
.bot-picker img,
.bot-picker b {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: #657995;
  color: white;
  font-size: 12px;
}
.bot-picker [data-provider='deepseek'] {
  background: #3562d6;
}
.bot-picker [data-provider='anthropic'] {
  background: #bb643b;
}
.bot-picker [data-provider='google'] {
  background: #476fae;
}
.bot-picker [data-provider='openai'] {
  background: #314350;
}
</style>

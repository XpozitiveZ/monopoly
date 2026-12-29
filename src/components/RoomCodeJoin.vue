<script setup>
import { nextTick, onMounted, onUnmounted, ref, watch } from 'vue'

const props = defineProps({ invite: String, disabled: Boolean, busy: Boolean, error: String })
const emit = defineEmits(['join', 'clear'])
const expanded = ref(false)
const root = ref(null)
const field = ref(null)
const code = ref('')
const caret = ref(0)
const incomplete = ref(false)
watch(
  () => props.error,
  (error) => {
    if (error && expanded.value) field.value?.select()
  },
  { flush: 'post' },
)

function open() {
  expanded.value = true
  nextTick(() => field.value?.focus())
}
function close() {
  if (props.busy) return
  expanded.value = false
  incomplete.value = false
  code.value = ''
  caret.value = 0
  emit('clear')
}
function outside(event) {
  if (expanded.value && !root.value.contains(event.target)) close()
}
onMounted(() => document.addEventListener('pointerdown', outside))
onUnmounted(() => document.removeEventListener('pointerdown', outside))

function normalize(value) {
  return value
    .replace(/[^a-z0-9]/gi, '')
    .toUpperCase()
    .slice(0, 4)
}
watch(
  () => props.invite,
  (value) => {
    if (!value) return
    code.value = normalize(value)
    caret.value = code.value.length
    open()
  },
  { immediate: true },
)
function update(event) {
  const el = event.target
  const pos = normalize(el.value.slice(0, el.selectionStart)).length
  code.value = el.value = normalize(el.value)
  el.setSelectionRange(pos, pos)
  caret.value = pos
  incomplete.value = false
  emit('clear')
}
function submit() {
  if (props.disabled || props.busy) return
  if (code.value.length !== 4) {
    incomplete.value = true
    field.value.focus()
    return
  }
  emit('join', code.value)
}
</script>
<template>
  <div ref="root" class="code-join" @keydown.esc="close">
    <button
      v-if="!expanded"
      class="join-toggle"
      type="button"
      :disabled="disabled || busy"
      @click="open"
    >
      Присоединиться по коду
    </button>
    <form v-else @submit.prevent="submit">
      <label class="digits" :class="{ invalid: error || incomplete }">
        <input
          ref="field"
          :value="code"
          aria-label="Код игры"
          autocomplete="off"
          autocapitalize="characters"
          spellcheck="false"
          :readonly="busy"
          @input="update"
          @select="caret = $event.target.selectionStart"
          @keyup="caret = $event.target.selectionStart"
          @click="$event.target.select()"
        />
        <span
          v-for="i in 4"
          :key="i"
          aria-hidden="true"
          :class="{ active: i === Math.min(caret + 1, 4) }"
          >{{ code[i - 1] }}</span
        >
      </label>
      <button
        class="confirm"
        type="submit"
        :disabled="disabled || busy"
        aria-label="Подтвердить код"
      >
        <svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="3"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="m5 12 5 5 9-10" />
        </svg>
      </button>
      <p v-if="error || incomplete" role="alert">{{ error || 'Введите все четыре символа.' }}</p>
    </form>
  </div>
</template>
<style scoped>
.code-join {
  position: relative;
  font-size: 14px;
  font-weight: 600;
  line-height: 1.3;
}
button {
  cursor: pointer;
  border: none;
  border-radius: 5px;
  height: 35px;
  font: inherit;
  transition: background 0.18s;
}
button:disabled {
  opacity: 0.55;
  cursor: default;
}
.join-toggle {
  color: #329ac6;
  background: #3bafda18;
  padding: 0 12px;
  white-space: nowrap;
}
.join-toggle:enabled:hover {
  background: #3bafda2b;
}
form,
.digits {
  display: flex;
  gap: 5px;
  align-items: center;
  margin: 0;
}
form {
  position: relative;
  width: fit-content;
  animation: expand 0.18s ease-out;
  transform-origin: right;
}
.digits {
  position: relative;
  cursor: text;
}
.digits input {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  font-size: 16px;
  cursor: text;
}
.digits span,
.confirm {
  display: grid;
  place-items: center;
  box-sizing: border-box;
  width: 35px;
  height: 35px;
  border-radius: 5px;
}
.digits span {
  font: 600 19px monospace;
  border: 1px solid #aab2bd75;
  background: var(--color-block-bg);
  color: var(--color-font);
}
.digits:focus-within .active {
  border-color: #3bafda;
  box-shadow: 0 0 0 2px #3bafda22;
}
.digits.invalid span {
  border-color: #df6372;
}
.confirm {
  background: #8cbb50;
  color: white;
  margin-left: 3px;
  padding: 0;
}
.confirm:enabled:hover {
  background: #79aa3e;
}
svg {
  width: 22px;
}
p {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  padding: 9px 12px;
  background: var(--color-block-bg, #fff);
  color: #da4553;
  box-shadow: 0 3px 14px #0002;
  border-radius: 6px;
  z-index: 5;
  width: 100%;
  margin: 0;
  font-size: 13px;
}
@keyframes expand {
  from {
    opacity: 0;
    transform: scaleX(0.85);
  }
}
@media (prefers-reduced-motion: reduce) {
  form {
    animation: none;
  }
}
</style>

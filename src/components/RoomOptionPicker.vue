<script setup>
import { onUnmounted } from 'vue'

const value = defineModel({ type: Number, required: true })
const props = defineProps({
  label: { type: String, required: true },
  options: { type: Array, required: true },
  text: { type: String, required: true },
})
let wheelTimer

function step(direction) {
  const index = props.options.indexOf(value.value)
  value.value = props.options[(index + direction + props.options.length) % props.options.length]
}

function onWheel(event) {
  if (!event.deltaY || Math.abs(event.deltaY) < Math.abs(event.deltaX)) return
  event.preventDefault()
  if (!wheelTimer) step(Math.sign(event.deltaY))
  clearTimeout(wheelTimer)
  wheelTimer = setTimeout(() => {
    wheelTimer = undefined
  }, 260)
}

onUnmounted(() => clearTimeout(wheelTimer))
</script>

<template>
  <div
    class="picker"
    role="spinbutton"
    tabindex="0"
    :aria-label="label"
    :aria-valuenow="value"
    :aria-valuemin="options[0]"
    :aria-valuemax="options.at(-1)"
    :aria-valuetext="text"
    @wheel="onWheel"
    @keydown.left.prevent="step(-1)"
    @keydown.right.prevent="step(1)"
    @keydown.up.prevent="step(-1)"
    @keydown.down.prevent="step(1)"
  >
    <button type="button" :aria-label="label + ': назад'" @click="step(-1)">‹</button>
    <slot>
      <svg
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        aria-hidden="true"
      >
        <circle cx="12" cy="12" r="9" />
        <path d="M12 6v6l4 2" />
      </svg>
    </slot>
    <span>{{ text }}</span>
    <button type="button" :aria-label="label + ': вперёд'" @click="step(1)">›</button>
  </div>
</template>

<style scoped>
.picker {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  min-height: 34px;
  user-select: none;
  touch-action: pan-y;
}
.picker :deep(svg) {
  flex: 0 0 22px;
  width: 22px;
  height: 22px;
}
.picker span {
  min-width: 64px;
  text-align: center;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
.picker button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 0;
  padding: 0;
  width: 26px;
  height: 30px;
  background: transparent;
  color: inherit;
  font-size: 24px;
  line-height: 1;
  cursor: pointer;
}
.picker button:hover {
  color: var(--color-link-font);
}
.picker:focus-visible {
  outline: 2px solid var(--color-link-font);
  outline-offset: 2px;
}
</style>

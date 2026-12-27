<script setup>
import { ref, nextTick, onMounted, onUnmounted } from 'vue'
const props = defineProps({ compact: Boolean, label: String })
const emit = defineEmits(['search', 'edit'])
const expanded = ref(false)
const input = ref(null)
const form = ref(null)
const nick = ref('')
function close() {
  if (!props.compact) return
  expanded.value = false
  nick.value = ''
  input.value.blur()
}
function outside(event) {
  if (!form.value.contains(event.target)) close()
}
onMounted(() => {
  if (props.compact) document.addEventListener('pointerdown', outside, true)
})
onUnmounted(() => document.removeEventListener('pointerdown', outside, true))
async function submit() {
  if (props.compact && !expanded.value) {
    expanded.value = true
    await nextTick()
  } else if (nick.value.trim()) {
    emit('search', nick.value.trim())
    close()
    return
  }
  input.value.focus()
}
</script>
<template>
  <form
    ref="form"
    role="search"
    class="player-finder"
    :class="{ compact, expanded }"
    @submit.prevent="submit"
    @keydown.esc="close"
  >
    <input
      ref="input"
      v-model="nick"
      :placeholder="label"
      :aria-label="label"
      maxlength="20"
      autocomplete="off"
      :disabled="compact && !expanded"
      @input="emit('edit')"
    />
    <button
      type="submit"
      :aria-label="compact ? 'Поиск игрока' : 'Открыть диалог'"
      :aria-expanded="compact ? expanded : undefined"
    >
      <svg
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2.3"
        stroke-linecap="round"
        aria-hidden="true"
      >
        <circle cx="10" cy="10" r="7.5" />
        <path d="m16 16 6 6" />
      </svg>
    </button>
  </form>
</template>
<style scoped>
.player-finder {
  position: relative;
  height: 40px;
  margin: 0;
}
.compact {
  width: 40px;
  margin-right: 6px;
  transition: width 0.22s ease;
}
.compact.expanded {
  width: clamp(170px, 21vw, 240px);
}
.player-finder input {
  width: 100%;
  height: 100%;
  box-sizing: border-box;
  padding: 0 40px 0 13px;
  font: inherit;
  font-size: 15px;
  color: var(--color-font);
  background: var(--color-block-bg, #fff);
  border: 1px solid #aab2bd66;
  border-radius: 7px;
  transition:
    opacity 0.18s,
    border-color 0.18s;
}
.player-finder input:focus {
  outline: none;
  border-color: #3bafda;
  box-shadow: 0 0 0 3px #3bafda16;
}
.compact:not(.expanded) input {
  opacity: 0;
  pointer-events: none;
}
.player-finder button {
  display: grid;
  place-items: center;
  position: absolute;
  right: 0;
  top: 0;
  height: 40px;
  width: 40px;
  border: 0;
  background: none;
  cursor: pointer;
  padding: 0;
  color: #98a2ae;
  transition: color 0.1s;
}
.player-finder button:hover,
.player-finder:focus-within button {
  color: #3bafda;
}
.player-finder.compact:not(.expanded) button {
  color: var(--nav-icon);
}
.player-finder.compact:not(.expanded) button:is(:hover, :focus-visible) {
  color: var(--nav-icon-hover);
}
svg {
  width: 21px;
  height: 21px;
}
@media (max-width: 850px) {
  .player-finder.compact.expanded button {
    color: var(--nav-icon-hover);
  }
  .compact.expanded {
    width: 40px;
  }
  .compact input {
    position: absolute;
    right: -88px;
    top: calc(100% + 15px);
    width: min(300px, calc(100vw - 32px));
    padding-right: 13px;
    box-shadow: 0 7px 25px #28324326;
  }
}
</style>

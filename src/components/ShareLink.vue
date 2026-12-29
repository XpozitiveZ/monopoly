<script setup>
import { ref, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
const props = defineProps({
  to: { type: Object, required: true },
  label: { type: String, required: true },
})
const router = useRouter()
const copied = ref(false)
let timer
async function copy() {
  const url = new URL(router.resolve(props.to).href, location.origin).href
  try {
    await navigator.clipboard.writeText(url)
    copied.value = true
    clearTimeout(timer)
    timer = setTimeout(() => (copied.value = false), 1800)
  } catch {
    window.prompt('Скопируйте ссылку', url)
  }
}
onUnmounted(() => clearTimeout(timer))
</script>
<template>
  <button type="button" class="share-link" :aria-label="label" :title="label" @click.stop="copy">
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-linecap="round"
      stroke-linejoin="round"
      stroke-width="1.9"
      aria-hidden="true"
    >
      <path v-if="copied" d="M4 13l5 5L20 6" />
      <g v-else>
        <circle cx="6" cy="12" r="3" />
        <circle cx="18" cy="5" r="3" />
        <circle cx="18" cy="19" r="3" />
        <path d="M8.6 10.5l6.8-4m-6.8 7l6.8 4" />
      </g>
    </svg>
    <span role="status">{{ copied ? 'Ссылка скопирована' : '' }}</span>
  </button>
</template>
<style scoped>
.share-link {
  position: relative;
  display: inline-grid;
  place-items: center;
  flex: none;
  width: 32px;
  height: 32px;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: var(--color-font-2, #9caebc);
  cursor: pointer;
  padding: 0;
  vertical-align: middle;
}
.share-link:hover,
.share-link:focus-visible {
  color: #299e88;
  background: #39b89918;
}
svg {
  width: 19px;
  height: 19px;
}
span:not(:empty) {
  position: absolute;
  bottom: calc(100% + 5px);
  right: 0;
  padding: 7px 10px;
  background: #25323d;
  color: white;
  border-radius: 6px;
  white-space: nowrap;
  z-index: 10;
  font: 500 13px/1.3 sans-serif;
  pointer-events: none;
}
</style>

import { ref, readonly } from 'vue'

const STORAGE_KEY = 'theme'
const isDark = ref(false)

export const darkTheme = readonly(isDark)

function applyTheme(enabled) {
  isDark.value = enabled
  if (enabled) {
    document.body.setAttribute('theme', 'dark')
  } else {
    document.body.removeAttribute('theme')
  }
}

export function initTheme() {
  try {
    applyTheme(localStorage.getItem(STORAGE_KEY) === 'dark')
  } catch {
    // The light theme remains active when storage is unavailable.
  }
}

export function setDarkTheme(enabled) {
  applyTheme(enabled)
  try {
    if (enabled) localStorage.setItem(STORAGE_KEY, 'dark')
    else localStorage.removeItem(STORAGE_KEY)
  } catch {
    // The selected theme still applies for the current page.
  }
}

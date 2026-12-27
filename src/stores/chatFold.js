import { nextTick, onUnmounted, ref } from 'vue'

const storageKey = 'lobby:chat-collapsed'

export function useChatFold() {
  const chat = ref(null)
  const chatCollapsed = ref(false)
  try {
    chatCollapsed.value = localStorage.getItem(storageKey) === '1'
  } catch {
    /* Storage may be disabled. */
  }

  // Keep the full layout while the compositor reveals or clips the chat.
  const layoutCollapsed = ref(chatCollapsed.value)
  let animations = []

  function finish() {
    layoutCollapsed.value = chatCollapsed.value
    for (const animation of animations) animation.cancel()
    animations = []
  }
  onUnmounted(finish)

  async function toggleChat() {
    chatCollapsed.value = !chatCollapsed.value
    try {
      localStorage.setItem(storageKey, chatCollapsed.value ? '1' : '0')
    } catch {
      /* Keep the current setting in memory. */
    }

    const panel = chat.value
    if (!panel.animate || window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      finish()
      return
    }
    if (animations.length) {
      for (const animation of animations) animation.reverse()
      return
    }

    const title = panel.querySelector('.Gchat-title')
    const body = panel.querySelector('.Gchat-fold')
    const footer = panel.closest('.site-shell')?.querySelector('.footer')
    const measure = () => ({
      height: panel.getBoundingClientRect().height,
      title: title.offsetTop,
      footer: footer?.offsetTop,
    })

    // Measure both endpoints once. The footer may be pinned to the bottom
    // of a short page, so it need not move as far as the room list.
    const before = measure()
    layoutCollapsed.value = chatCollapsed.value
    await nextTick()
    if (!chat.value) return
    const after = measure()
    const [expanded, collapsed] = chatCollapsed.value ? [before, after] : [after, before]
    layoutCollapsed.value = false
    await nextTick()
    if (!chat.value) return

    const distance = expanded.height - collapsed.height
    const options = {
      duration: 330,
      easing: 'cubic-bezier(.37, 0, .25, 1)',
      direction: chatCollapsed.value ? 'normal' : 'reverse',
      fill: 'both',
    }
    function animate(element, frames) {
      animations.push(element.animate(frames, options))
    }
    function shift(element, dy) {
      if (dy) animate(element, { translate: ['0 0', '0 ' + dy + 'px'] })
    }
    const radius = getComputedStyle(panel).borderRadius
    animate(panel, {
      clipPath: [0, distance].map((px) => `inset(0 0 ${px}px round ${radius})`),
    })
    animate(body, { opacity: [1, 0] })
    shift(title, collapsed.title - expanded.title)
    for (let sibling = panel.nextElementSibling; sibling; sibling = sibling.nextElementSibling) {
      shift(sibling, -distance)
    }
    if (footer) shift(footer, collapsed.footer - expanded.footer)
    animations[0].onfinish = finish
  }

  return { chat, chatCollapsed, layoutCollapsed, toggleChat }
}

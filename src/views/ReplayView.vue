<script setup>
import { computed, ref, shallowRef, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import GameLayout from '@/layouts/GameLayout.vue'
import ShareLink from '@/components/ShareLink.vue'
import MoveGrade from '@/components/MoveGrade.vue'
import { request } from '@/mocks/api'

const route = useRoute(),
  router = useRouter()
const frames = shallowRef([])
const index = ref(0),
  speed = ref(1),
  playing = ref(false),
  progress = ref(0)
const error = ref('')
const current = computed(() => frames.value[index.value])
const analysis = ref({})
const done = ref(0)
let pollTimer,
  cursor = 0
async function pollAnalysis() {
  if (disposed || !current.value) return
  try {
    const data = await request(
      '/tables/' + encodeURIComponent(current.value.roomId) + '/analysis',
      { focus: current.value.version, after: cursor },
    )
    if (disposed) return
    for (const frame of data.frames) analysis.value[frame.version] = frame
    done.value = data.ready
    cursor = data.cursor
    if (data.ready === data.total && Object.keys(analysis.value).length === data.total) return
    if (data.ready === data.total) cursor = 0
    pollTimer = setTimeout(pollAnalysis, 1400)
  } catch (e) {
    if (!disposed && ![401, 403, 404].includes(e.status)) pollTimer = setTimeout(pollAnalysis, 5000)
  }
}
const interval = computed(() => {
  const next = frames.value[index.value + 1]
  return next ? Math.max(0, Date.parse(next.serverTime) - Date.parse(current.value.serverTime)) : 0
})
const journal = computed(() => {
  const messages = []
  const ends = frames.value.map((frame) => messages.push(...frame.messages))
  return { messages, ends }
})
const last = computed(() => frames.value.length - 1)
// Compare recorded frames, not the last rendered state: seeking can skip steps.
const managedField = computed(() => {
  const frame = current.value
  if (!['build', 'sell', 'mortgage', 'redeem'].includes(frame.action)) return null
  const previous = frames.value[index.value - 1].lots
  return (
    frame.lots.find((lot) => {
      const old = previous.find((f) => f.index === lot.index)
      return old && (old.level !== lot.level || old.mortgaged !== lot.mortgaged)
    })?.index ?? null
  )
})
const board = computed(() =>
  frames.value[0].fields.map((f) => ({
    ...f,
    owner: null,
    level: 0,
    mortgaged: false,
    mortgageTurns: 0,
    mortgageRound: 0,
    labelValue: f.price || 0,
    labelUnit: 'k',
  })),
)
const snapshot = computed(() => {
  const frame = current.value
  const fields = board.value.slice()
  for (const lot of frame.lots) fields[lot.index] = { ...fields[lot.index], ...lot }
  const messages = journal.value.messages.slice(0, journal.value.ends[index.value])
  return {
    ...frame,
    fields,
    messages,
    managedField: managedField.value,
    self: -1,
  }
})
const caption = computed(() => {
  const f = current.value
  const m = f.messages.at(-1)
  if (m) return [f.players[m.player]?.name, m.text].filter(Boolean).join(' ')
  const phases = {
    roll: 'Ход',
    dice: 'Бросок',
    moving: 'Движение',
    chance: 'Шанс',
    auction: 'Аукцион',
    buy: 'Покупка',
    rent: 'Аренда',
    trade: 'Договор',
    debt: 'Оплата',
    bankruptcy: 'Банкротство',
    finished: 'Игра завершена',
    portal: 'Портал',
    roulette: 'Рулетка',
    wheelResult: f.wheel?.faces ? 'Результат джекпота' : 'Результат рулетки',
    speedChoice: 'Выбор поля',
    portalOffer: 'Открытие портала',
    jackpot: 'Джекпот',
  }
  return (phases[f.phase] || 'Действие') + ' · ' + f.players[f.auction?.queue[0] ?? f.turn].name
})
function seek(n) {
  playing.value = false
  index.value = Math.max(0, Math.min(last.value, n))
  progress.value = 0
}
function toggle() {
  if (index.value === last.value) seek(0)
  playing.value = !playing.value
}
const speeds = [8, 4, 2, 1, 0.5]
function shortcut(event) {
  if (
    !current.value ||
    event.defaultPrevented ||
    event.altKey ||
    event.metaKey ||
    event.target?.isContentEditable ||
    event.target?.matches?.('textarea,input:not([type=range])')
  )
    return
  const key = event.key
  if (![' ', 'ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(key)) return
  event.preventDefault()
  if (key === ' ') {
    if (!event.repeat) toggle()
    return
  }
  if (key === 'ArrowUp' || key === 'ArrowDown') {
    const next = speeds.indexOf(speed.value) + (key === 'ArrowUp' ? -1 : 1)
    speed.value = speeds[Math.max(0, Math.min(speeds.length - 1, next))]
    return
  }
  const steps = event.shiftKey ? 10 : event.ctrlKey ? 5 : 1
  seek(index.value + (key === 'ArrowLeft' ? -steps : steps))
}
function exit() {
  if (window.history.state?.back) router.back()
  else router.replace('/games')
}
let raf,
  previous = 0,
  disposed = false
function animate(now) {
  if (playing.value && index.value < last.value) {
    const decision =
      [
        'buy',
        'rent',
        'debt',
        'auction',
        'chance',
        'portal',
        'portalOffer',
        'jackpot',
        'roulette',
        'wheelResult',
        'speedChoice',
      ].includes(current.value.phase) || managedField.value != null
    const duration =
      current.value.deal || current.value.phase === 'bankruptcy'
        ? 5000
        : Math.min(3000, Math.max(decision ? 2000 : 800, interval.value))
    progress.value += (Math.min(100, now - previous) * speed.value) / duration
    if (progress.value >= 1) {
      index.value++
      progress.value = 0
      if (index.value === last.value) playing.value = false
    }
  }
  previous = now
  raf = requestAnimationFrame(animate)
}
onMounted(async () => {
  window.addEventListener('keydown', shortcut)
  try {
    const data = await request('/tables/' + encodeURIComponent(route.params.roomId) + '/replay')
    if (disposed) return
    if (!data.length) throw new Error('Повтор недоступен.')
    frames.value = data
    const version = Number(route.query.step)
    if (version) seek(data.findIndex((f) => f.version === version))
    else playing.value = true
    pollAnalysis()
    raf = requestAnimationFrame(animate)
  } catch (e) {
    error.value = e.message
  }
})
onUnmounted(() => {
  window.removeEventListener('keydown', shortcut)
  disposed = true
  clearTimeout(pollTimer)
  cancelAnimationFrame(raf)
})
</script>
<template>
  <div class="replay">
    <GameLayout
      v-if="current"
      replay
      :initial="snapshot"
      :evaluation="analysis[current.version]"
      :reviews="analysis"
      :progress="progress"
      :interval="interval"
      :paused="!playing"
    />
    <div v-else class="loading">{{ error || 'Загружаем повтор…' }}</div>
    <div class="controls">
      <template v-if="current">
        <div class="caption">
          <b>Повтор · Раунд {{ current.round }}</b
          ><MoveGrade
            v-if="analysis[current.version]?.review"
            :review="analysis[current.version].review"
          /><span class="caption-text">{{ caption }}</span
          ><small v-if="done < frames.length">Анализ {{ done }}/{{ frames.length }}</small
          ><small>{{ index + 1 }} / {{ frames.length }}</small>
        </div>
        <input
          aria-label="Действие"
          type="range"
          min="0"
          :max="last"
          :value="index"
          @input="seek(+$event.target.value)"
        />
        <div class="buttons">
          <button aria-label="Назад на действие" :disabled="!index" @click="seek(index - 1)">
            ❮
          </button>
          <button class="play" :aria-label="playing ? 'Пауза' : 'Воспроизвести'" @click="toggle">
            {{ playing ? 'Ⅱ' : index === last ? '↻' : '▶' }}
          </button>
          <button
            aria-label="Вперёд на действие"
            :disabled="index === last"
            @click="seek(index + 1)"
          >
            ❯
          </button>
          <select v-model="speed" aria-label="Скорость">
            <option v-for="n in speeds" :key="n" :value="n">{{ n }}×</option>
          </select>
          <ShareLink
            label="Скопировать ссылку на повтор"
            :to="{ name: 'replay', params: { roomId: current.roomId } }"
          />
          <button @click="exit">Выйти</button>
        </div>
      </template>
      <button v-else @click="exit">Назад</button>
    </div>
  </div>
</template>
<style scoped>
.replay {
  position: fixed;
  inset: 0;
  background: #262c2f;
  color: white;
  display: grid;
  place-items: center;
}
.controls {
  position: fixed;
  bottom: 0;
  left: 0;
  right: 0;
  height: 106px;
  box-sizing: border-box;
  padding: 9px max(10px, calc((100vw - 860px) / 2));
  background: #191f23;
  z-index: 200;
  font-size: 14px;
}
.caption,
.buttons {
  display: flex;
  align-items: center;
  gap: 8px;
  justify-content: center;
  white-space: nowrap;
}
.caption-text {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
}
.caption b {
  color: #81d6ba;
}
input {
  width: 100%;
  margin: 7px 0;
  accent-color: #37bc9d;
  cursor: pointer;
}
.buttons > button:not(.share-link),
select {
  height: 34px;
  background: #364149;
  color: white;
  border: 0;
  border-radius: 6px;
  cursor: pointer;
  padding: 0 10px;
  font: inherit;
  min-width: 0;
}
.play,
button:hover {
  background: #269d84;
}
button:disabled {
  opacity: 0.4;
}
@media (max-width: 520px) {
  .buttons {
    gap: 4px;
  }
  button,
  select {
    padding: 0 6px;
    font-size: 13px;
  }
  .caption {
    font-size: 12px;
  }
}
</style>

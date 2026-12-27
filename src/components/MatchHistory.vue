<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { request } from '@/mocks/api'

const props = defineProps({ profile: { type: Object, required: true } })
const games = ref([])

const selected = ref(null)
const log = ref(null)
const error = ref('')
const loading = ref(true)

const colors = ['#df565d', '#359ed7', '#8d70c8', '#33b493', '#df9d38']
function clock(seconds) {
  return Math.floor(seconds / 60) + ':' + String(seconds % 60).padStart(2, '0')
}
let timer,
  disposed = false
async function refresh() {
  try {
    games.value = await request('/history/' + encodeURIComponent(props.profile.nick))
  } catch (e) {
    if (!games.value.length) error.value = e.message
  } finally {
    loading.value = false
    if (!disposed) timer = setTimeout(refresh, 10000)
  }
}
onMounted(refresh)
onUnmounted(() => {
  disposed = true
  clearTimeout(timer)
})
async function toggle(id) {
  selected.value = selected.value === id ? null : id
  if (!selected.value) return
  log.value = null
  error.value = ''
  try {
    const items = await request('/tables/' + id + '/history')
    if (selected.value === id) log.value = items
  } catch (e) {
    if (selected.value === id) error.value = e.message
  }
}

function duration(match) {
  const seconds = Math.max(
    0,
    Math.floor((Date.parse(match.ended) - Date.parse(match.started)) / 1000),
  )
  return Math.floor(seconds / 60) + ':' + String(seconds % 60).padStart(2, '0')
}
</script>
<template>
  <div class="widther history">
    <section class="block">
      <h2 class="title title-3">История партий</h2>
      <p v-if="error" class="paragraph" role="alert">{{ error }}</p>
      <p v-else-if="loading || !games.length" class="emptylistmessage">
        {{ loading ? 'Загрузка…' : 'Здесь появятся сыгранные партии.' }}
      </p>
      <article v-for="match in games" :key="match.roomId">
        <div class="row">
          <template v-if="!match.ended"
            ><strong class="live"><i />В игре</strong>
            <span class="roster"
              >{{ match.players.join(' · ')
              }}<small>{{ match.title }} · Раунд {{ match.round }}</small></span
            >
            <RouterLink class="btn btn-ok" :to="{ name: 'game', params: { roomId: match.roomId } }"
              >Посмотреть</RouterLink
            >
          </template>
          <template v-else>
            <button
              type="button"
              class="match"
              :aria-expanded="selected === match.roomId"
              @click="toggle(match.roomId)"
            >
              <strong :class="match.won ? 'win' : 'loss'"
                >{{ match.won ? 'Победа' : 'Поражение' }}
                <small v-if="match.ratingDelta"
                  >{{ match.ratingDelta > 0 ? '+' : '' }}{{ match.ratingDelta }} Elo</small
                >
              </strong>
              <span class="roster"
                >{{ match.players.join(' · ') }}
                <small
                  >{{ match.title }} {{ match.teams ? '2×2' : '' }} ·
                  {{ new Date(match.ended).toLocaleString('ru-RU') }} · {{ duration(match) }} ·
                  Раунд {{ match.round }}</small
                >
              </span>
              <span>{{ match.score.toLocaleString('ru-RU') }}<small>Счёт</small></span>
              <span
                >{{ match.peakCapital.toLocaleString('ru-RU') }}k<small>Макс. капитал</small></span
              >
              <span aria-hidden="true">{{ selected === match.roomId ? '⌃' : '⌄' }}</span>
            </button>
            <RouterLink class="watch" :to="{ name: 'replay', params: { roomId: match.roomId } }"
              >▶ Повтор</RouterLink
            >
          </template>
        </div>
        <div v-if="selected === match.roomId && !error" class="journal">
          <p v-if="!log?.length">{{ log ? 'Журнал недоступен' : 'Загрузка…' }}</p>
          <template v-for="(item, i) in log" :key="item.id">
            <div v-if="item.round !== log[i - 1]?.round" class="round">Раунд {{ item.round }}</div>
            <RouterLink
              class="event"
              :style="{ '--accent': colors[item.player] || '#8393a6' }"
              :to="{
                name: 'replay',
                params: { roomId: match.roomId },
                query: { step: item.version },
              }"
              title="Открыть этот момент"
            >
              <time>{{ clock(item.elapsed) }}</time
              ><i /><span
                ><b v-if="item.player != null">{{ match.players[item.player] }}&nbsp;</b
                >{{ item.text }}</span
              ><em>▶</em>
            </RouterLink>
          </template>
        </div>
      </article>
    </section>
  </div>
</template>
<style scoped>
.history {
  position: relative;
  margin-top: -72px;
  padding-bottom: 35px;
}
article {
  margin: 0 20px;
  border-top: 1px solid var(--color-border-1);
}
.row,
.match,
.live {
  display: flex;
  align-items: center;
  gap: 14px;
}
.row {
  padding: 17px 0;
}
.live {
  gap: 7px;
  color: #27ae90;
}
i {
  display: block;
  width: 8px;
  height: 8px;
  background: var(--accent, #37bc9d);
  border-radius: 100%;
}
a.watch {
  background: #39b89918;
  color: #23977c;
  border-radius: 6px;
  padding: 8px 12px;
  border: 0 !important;
  white-space: nowrap;
  font-weight: 600;
}
a.watch:hover {
  background: #39b89930;
}
.match {
  flex: 1;
  min-width: 0;
  border: none;
  background: none;
  width: 100%;
  text-align: left;
  color: inherit;
  font: inherit;
  cursor: pointer;
}
.roster {
  flex: 1;
  overflow-wrap: anywhere;
}
.win {
  color: #74ae36;
}
.loss {
  color: #da4553;
}
small {
  display: block;
  color: var(--color-font-2);
  margin-top: 4px;
}
.round {
  position: sticky;
  top: 0;
  padding: 9px 14px;
  font-weight: 600;
  background: var(--color-block-bg, #fff);
  border-bottom: 1px solid #aab2bd25;
}
a.event {
  display: grid;
  grid-template-columns: 48px 9px 1fr 14px;
  align-items: center;
  gap: 10px;
  padding: 8px 14px;
  color: inherit;
  border: 0 !important;
  font-size: 14px;
  line-height: 1.45;
  overflow-wrap: anywhere;
}
.event:hover {
  background: #3bafda10;
}
.event time,
.event em {
  color: var(--color-font-2);
  font-size: 12px;
  font-style: normal;
  font-variant-numeric: tabular-nums;
}
.event b,
.event:hover em {
  color: var(--accent);
}
.journal {
  border-radius: 8px;
  max-height: 300px;
  overflow: auto;
  background: #aab2bd14;
  padding: 0;
  line-height: 1.75;
  margin-bottom: 15px;
}
@media (max-width: 760px) {
  .row {
    flex-wrap: wrap;
  }
  .match {
    min-width: 100%;
  }
  .match {
    flex-wrap: wrap;
    gap: 10px;
  }
  .roster {
    flex-basis: 100%;
  }
}
</style>

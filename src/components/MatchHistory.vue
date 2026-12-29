<script setup>
import ShareLink from './ShareLink.vue'
import { onMounted, onUnmounted, ref } from 'vue'
import { request } from '@/mocks/api'

const props = defineProps({ profile: { type: Object, required: true } })
const games = ref([])

const selected = ref(null)
const logs = ref({})
const pending = new Set()
const scoreHelp = 'Сумма всей аренды, полученной от других игроков за партию.'
const capitalHelp =
  'Самый большой капитал за партию: деньги, полная стоимость компаний и построек. Заложенные компании учитываются по залоговой стоимости.'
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
  error.value = ''
  if (!selected.value || logs.value[id] || pending.has(id)) return
  pending.add(id)
  try {
    logs.value[id] = await request('/tables/' + id + '/history')
  } catch (e) {
    if (selected.value === id) {
      selected.value = null
      error.value = e.message
    }
  } finally {
    pending.delete(id)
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
              <strong :class="match.won ? 'win' : 'loss'">
                <svg
                  class="outcome"
                  viewBox="0 0 24 24"
                  role="img"
                  :aria-label="match.won ? 'Победа' : 'Поражение'"
                >
                  <title>{{ match.won ? 'Победа' : 'Поражение' }}</title>
                  <circle cx="12" cy="12" r="12" fill="currentColor" />
                  <path
                    :d="match.won ? 'M6.5 12.5l3.5 3.5 7.5-8' : 'M8 8l8 8M16 8l-8 8'"
                    stroke="white"
                    fill="none"
                    stroke-width="2.4"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                  />
                </svg>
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
              <span class="metric"
                >{{ match.score.toLocaleString('ru-RU') }}<small>Счёт</small
                ><span class="hint" aria-hidden="true">?</span
                ><span class="explanation" role="tooltip">{{ scoreHelp }}</span></span
              >
              <span class="metric"
                >{{ match.peakCapital.toLocaleString('ru-RU') }}k<small>Макс. капитал</small
                ><span class="hint" aria-hidden="true">?</span
                ><span class="explanation" role="tooltip">{{ capitalHelp }}</span></span
              >
              <svg class="arrow" viewBox="0 0 24 24" aria-hidden="true">
                <path
                  d="M6 9l6 6 6-6"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2.2"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                />
              </svg>
            </button>
            <RouterLink
              v-if="match.hasReplay"
              class="watch"
              :to="{ name: 'replay', params: { roomId: match.roomId } }"
              >▶ Повтор</RouterLink
            >
            <ShareLink
              v-if="match.hasReplay"
              label="Скопировать ссылку на повтор"
              :to="{ name: 'replay', params: { roomId: match.roomId } }"
            />
          </template>
        </div>
        <p v-if="selected === match.roomId && !logs[match.roomId]" class="loading" role="status">
          Загрузка…
        </p>
        <Transition name="expand">
          <div v-if="selected === match.roomId && logs[match.roomId]" class="journal-shell">
            <div class="clip">
              <div class="journal">
                <p v-if="!logs[match.roomId].length">Журнал недоступен</p>
                <template v-for="(item, i) in logs[match.roomId]" :key="item.id">
                  <div v-if="item.round !== logs[match.roomId][i - 1]?.round" class="round">
                    Раунд {{ item.round }}
                  </div>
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
            </div>
          </div>
        </Transition>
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
.outcome {
  display: block;
  width: 26px;
  height: 26px;
  margin: auto;
}
.arrow {
  flex: 0 0 26px;
  width: 26px;
  height: 26px;
  box-sizing: border-box;
  padding: 4px;
  border-radius: 50%;
  background: #90a0b423;
  color: var(--color-font-2);
  transition: transform 0.26s ease;
}
.match[aria-expanded='true'] .arrow {
  transform: rotate(180deg);
}
.metric {
  position: relative;
  padding-right: 19px;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
.hint {
  position: absolute;
  right: 0;
  top: 2px;
  display: grid;
  place-items: center;
  width: 15px;
  height: 15px;
  color: #fff;
  background: #8294a8;
  font-size: 11px;
  font-weight: bold;
  border-radius: 50%;
  opacity: 0;
}
.metric:hover .hint,
.match:focus-visible .hint {
  opacity: 1;
}
.explanation {
  position: absolute;
  z-index: 6;
  bottom: calc(100% + 8px);
  right: 0;
  box-sizing: border-box;
  width: min(224px, 65vw);
  padding: 10px 12px;
  border-radius: 7px;
  color: #fff;
  background: #25323d;
  box-shadow: 0 4px 14px #0003;
  font: 400 13px/1.45 sans-serif;
  white-space: normal;
  visibility: hidden;
  opacity: 0;
  pointer-events: none;
}
.metric:hover .explanation {
  transition:
    visibility 0s 0.45s,
    opacity 0.14s 0.45s;
  visibility: visible;
  opacity: 1;
}
.journal-shell {
  display: grid;
  grid-template-rows: 1fr;
}
.clip {
  min-height: 0;
  overflow: hidden;
}
.expand-enter-active,
.expand-leave-active {
  transition:
    grid-template-rows 0.32s ease,
    opacity 0.25s ease;
}
.expand-enter-from,
.expand-leave-to {
  grid-template-rows: 0fr;
  opacity: 0;
}
.loading {
  position: absolute;
  left: 36px;
  font-size: 12px;
  transform: translateY(-16px);
}
@media (prefers-reduced-motion: reduce) {
  .arrow,
  .expand-enter-active,
  .expand-leave-active {
    transition: none;
  }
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
  .metric .explanation {
    left: 0;
    right: auto;
    width: min(185px, 48vw);
  }
  .metric:nth-last-child(2) .explanation {
    left: auto;
    right: 0;
  }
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

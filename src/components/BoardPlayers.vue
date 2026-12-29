<script setup>
import { botName } from '@/botModels'
import { computed, ref, watch } from 'vue'

const props = defineProps({
  players: Array,
  teams: Boolean,
  timers: Boolean,
  active: Number,
  game: Object,
  blocked: Array,
})
const emit = defineEmits(['select', 'surrender', 'contract', 'talk', 'block', 'ignore'])

const action = ref('')
watch(
  () => props.active,
  () => {
    action.value = ''
  },
)

const acting = computed(() =>
  props.game.phase === 'finished'
    ? -1
    : (props.game.offer?.to ??
      props.game.tradeParties?.[1] ??
      props.game.auction?.queue[0] ??
      props.game.turn),
)
const alert = computed(() => props.game.seconds <= 10)
</script>

<template>
  <aside class="table-body-players">
    <template v-for="(player, i) in players" :key="i">
      <div v-if="teams && i === 2" class="table-body-players-vs" aria-label="Против"></div>
      <div
        class="table-body-players-card"
        :mnpl-leaved="player.status && player.status !== 'active' ? 1 : null"
        :mnpl-order="i"
        :mnpl-team="teams ? Math.floor(i / 2) : null"
        :mnpl-opened="active === i ? (i >= 2 ? 2 : 1) : null"
        :mnpl-action_player="i === acting ? 1 : null"
        @click.stop
      >
        <button
          class="table-body-players-card-body"
          :aria-expanded="active === i"
          @click="emit('select', active === i ? null : i)"
        >
          <svg v-if="player.connected === false" class="signal" viewBox="0 0 64 54">
            <title>Соединение потеряно</title>
            <path
              d="M4 15Q30 -5 56 15M13 25Q30 11 47 25M22 35Q30 28 38 35M30 45v1M55 27v10M55 46v1"
            />
          </svg>
          <div class="table-body-players-card-body-avatar">
            <div>
              <div
                :style="player.avatar ? { backgroundImage: 'url(' + player.avatar + ')' } : null"
              >
                <span v-if="!player.avatar" class="ion-person"></span>
              </div>
            </div>
          </div>
          <div class="table-body-players-card-body-nick">
            <div class="_nick">
              <div :title="botName(player.botModel)">{{ player.name }}</div>
            </div>
            <div v-if="player.ignored" class="_ignore" title="Игнорируется"></div>
          </div>
          <div v-if="player.status && player.status !== 'active'" class="out">
            {{ '$'.repeat(4) }} <small v-if="player.connected && !player.botModel">Наблюдает</small>
          </div>
          <div v-else class="table-body-players-card-body-money">
            {{ player.balance.toLocaleString('en-US') }}
          </div>
          <div
            v-if="timers && i === acting"
            class="table-body-players-card-body-timer"
            :class="{ _alert: alert }"
          >
            <svg viewBox="0 0 100 100">
              <circle
                cx="50"
                cy="50"
                r="46"
                pathLength="100"
                :stroke-dasharray="Math.min(100, game.seconds * 10) + ' 100'"
                transform="rotate(-90 50 50)"
              />
            </svg>
            <div>{{ alert ? '!' : Math.ceil(game.seconds) }}</div>
          </div>
        </button>
        <div v-if="active === i" class="table-body-players-card-menu">
          <template v-if="!action">
            <button
              v-if="
                !player.self &&
                (!game.allowedActions ||
                  (game.allowedActions.includes('propose') && player.status === 'active'))
              "
              class="_contract"
              @click="$emit('contract', i)"
            >
              Договор
            </button>
            <button
              v-if="
                player.botModel &&
                player.botModel !== 'local/go' &&
                player.status === 'active' &&
                game.self >= 0 &&
                players[game.self]?.status === 'active' &&
                game.phase !== 'finished'
              "
              @click="emit('talk', i)"
            >
              Обсудить договор
            </button>
            <RouterLink
              v-if="!player.botModel"
              class="_profile"
              :to="{ name: 'profile', params: { username: player.name } }"
              target="_blank"
              rel="noopener"
              @click="emit('select', null)"
              >Профиль</RouterLink
            >
            <RouterLink
              v-if="
                player.self &&
                player.status &&
                (player.status !== 'active' || game.phase === 'finished')
              "
              to="/games"
              >Выйти из игры</RouterLink
            >
            <button v-else-if="player.self" class="_leave" @click="action = 'Сдаться'">
              Сдаться
            </button>
            <template v-else-if="!player.botModel">
              <button class="_ignore" @click="$emit('ignore', i)">
                {{ player.ignored ? 'Не игнорировать' : 'Игнорировать' }}
              </button>
              <button class="_block" @click="$emit('block', player.name)">
                {{ blocked.includes(player.name) ? 'Убрать из ЧС' : 'Чёрный список' }}
              </button>
            </template>
          </template>
          <div v-else class="details">
            <strong>{{ action }}</strong>
            <template v-if="player.self">
              <p>
                {{
                  player.status
                    ? 'Сдаться и остаться наблюдателем?'
                    : 'Закрыть локальную игру и вернуться в поиск?'
                }}
              </p>
              <button @click="emit('surrender')">Да, сдаться</button>
            </template>
            <button @click="action = ''">Назад</button>
          </div>
        </div>
      </div>
    </template>
  </aside>
</template>

<style scoped src="@/assets/css/board-players.css"></style>
<style scoped>
.signal {
  position: absolute;
  top: 12px;
  right: 10px;
  width: 24px;
  stroke: #ffbe38;
  fill: none;
  stroke-linecap: round;
  stroke-width: 6;
}
[mnpl-leaved] .table-body-players-card-body {
  filter: grayscale(1);
  opacity: 0.65;
}
.out {
  font-size: 20px;
  margin-top: 3px;
}
.out small {
  display: block;
  font-size: 10px;
}
button {
  font: inherit;
  border: 0;
  color: inherit;
  cursor: pointer;
}
.ion-person {
  display: grid;
  place-items: center;
  height: 100%;
  font-size: 24px;
}
.table-body-players-card-menu {
  position: absolute;
  top: 100%;
  left: 0;
  width: 100%;
  background: #e6e9ed;
  color: #222;
  box-shadow: 0 6px 16px #0006;
}
[mnpl-opened='2'] .table-body-players-card-menu {
  top: auto;
  bottom: 100%;
}
.table-body-players-card-menu > :is(a, button) {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px;
  width: 100%;
  font-size: 14px;
  color: #161a1b;
  background: transparent;
  border-top: 1px solid #c8cfd8;
  text-decoration: none;
}
.table-body-players-card-menu > :is(a, button):hover {
  background: #fff;
}
.table-body-players-card-menu > :is(a, button)::before {
  content: '';
  width: 20px;
  height: 20px;
  background: center/contain no-repeat;
}
._profile::before {
  background-image: url('/board/profile.png') !important;
}
._ignore::before {
  background-image: url('/board/ignore.png') !important;
}
._block::before {
  background-image: url('/board/report.png') !important;
}
.details {
  padding: 10px;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.details :is(button, input, textarea, a, small) {
  display: block;
  width: 100%;
  margin: 5px 0;
  padding: 4px;
}
.details button {
  background: #fff;
}
</style>

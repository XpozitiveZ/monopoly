<script setup>
import { computed, reactive, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { auth } from '@/stores/auth'
import { apiBase, request, getLocalRoom, closeGameRoom } from '@/mocks/api'
import { fields, corners, visiting } from '@/assets/board'
import BoardFieldCard from '@/components/BoardFieldCard.vue'
import BoardPlayers from '@/components/BoardPlayers.vue'
import defaultAvatar from '@/assets/images/default_avatar.png'
import { jailToken } from '@/assets/jailToken'
import { createTable, money } from '@/mocks/table'
import TableContract from '@/components/TableContract.vue'
import TableDice from '@/components/TableDice.vue'
import TableHelper from '@/components/TableHelper.vue'
import TableCorner from '@/components/TableCorner.vue'
import WinMeter from '@/components/WinMeter.vue'
import MoveGrade from '@/components/MoveGrade.vue'

import { onlineTable } from '@/stores/onlineTable'
const props = defineProps({
  initial: Object,
  cacheKey: String,
  replay: Boolean,
  evaluation: Object,
  reviews: Object,
  progress: Number,
  interval: Number,
  paused: Boolean,
})
const route = useRoute()
const router = useRouter()
function surrender() {
  if (props.initial) {
    close()
    if (me.status !== 'active' || game.phase === 'finished') router.replace('/games')
    else table.dispatch({ type: 'surrender' })
    return
  }
  closeGameRoom(route.params.roomId)
  router.replace({ name: 'games' })
}
const room = computed(() =>
  props.initial
    ? {
        title: props.initial.title || 'Обычная игра',
        submode: 0,
        settings: { teams: props.initial.teams, timers: props.initial.timers },
      }
    : getLocalRoom(route.params.roomId),
)
const teams = computed(
  () => room.value?.settings?.teams ?? room.value?.players.some((p) => p.slot === 'vs') ?? false,
)
const initialBoard = computed(() => {
  const flagIndex = ['park', 'roulette', 'jackpot', 'wormhole'].findIndex((flag) =>
    room.value?.flags?.includes(flag),
  )
  const corner = room.value?.settings?.corner ?? flagIndex
  return fields.map((field, i) => (i === 20 ? (corners[corner] ?? field) : field))
})
const seats = computed(() => {
  const seats = room.value?.players.filter((p) => p.slot !== 'vs') ?? []
  const names = ['VoidStrider', 'Alexander', 'Artur', 'Marmozetka', 'F1SHKA'].filter(
    (name) => name !== auth.user.nick && !seats.some((seat) => seat.nick === name),
  )
  const count = teams.value ? 4 : Math.max(2, seats.length)
  const mine = seats.findIndex((seat) => seat.nick === auth.user.nick)
  const myIndex =
    mine >= 0
      ? mine
      : Math.max(
          0,
          seats.findIndex((seat) => !seat.nick),
        )
  return Array.from({ length: count }, (_, i) => {
    if (i === myIndex)
      return {
        self: true,
        name: auth.user.nick,
        avatar:
          auth.user.avatar || (auth.user.id === 6268939 ? '/board/avatar.webp' : defaultAvatar),
      }
    return { name: seats[i]?.nick ?? names.shift(), avatar: seats[i]?.avatar || defaultAvatar }
  })
})
const timers = room.value?.settings?.timers ?? !room.value?.flags?.includes('notimers')
const table = props.initial
  ? onlineTable(props.initial, props.cacheKey, props.replay)
  : createTable(seats.value, initialBoard.value, timers, room.value?.settings?.turnSeconds)
if (props.replay)
  watch(
    () => props.initial,
    (frame) => table.apply(frame),
  )
const { game } = table
if (props.replay)
  watch(
    () => props.progress,
    (fraction) => {
      table.tick(fraction * props.interval)
      if (game.phase === 'moving') {
        const steps = game.travel || game.dice.reduce((a, b) => a + b, 0)
        game.players[game.turn].position = (game.moveStart + Math.trunc(fraction * steps) + 40) % 40
      }
    },
  )
const { players, fields: board, self } = game
const me = players[self] ?? { status: 'spectator' }
const target = ref(null)
const mine = computed(() => game.turn === self)
const activePlayer = computed(() => players[game.turn])
const replayOffer = computed(() => (props.replay ? game.offer : null))
const offeredFields = computed(() =>
  replayOffer.value
    ? [...replayOffer.value.give.fields, ...replayOffer.value.receive.fields]
    : game.deal?.selected,
)
const matchClock = computed(() => {
  if (!game.endsAt || game.phase === 'finished') return ''
  const left = Math.max(
    0,
    Math.round((Date.parse(game.endsAt) - Date.parse(game.started)) / 1000) - game.elapsed,
  )
  return Math.floor(left / 60) + ':' + String(left % 60).padStart(2, '0')
})
const won = (team) => game.winningTeams?.includes(team) ?? game.winner === team
const helper = ref(false)
const options = reactive({ sound: 'Громкие', calm: false, spectators: true })
const chat = ref(null)
const lines = ref(null)
const panels = ref(null)
let panelObserver
let following = true
function trackScroll() {
  const el = chat.value
  following = el.scrollHeight - el.scrollTop - el.clientHeight < 6
}
function followLatest() {
  if (chat.value && following) chat.value.scrollTop = chat.value.scrollHeight
}
const message = ref('')
const channel = ref('all')
const blockKey = 'table-blocked-' + auth.user.id
const blocked = ref(JSON.parse(localStorage.getItem(blockKey) || '[]'))
async function block(name) {
  if (apiBase) {
    try {
      await request(
        '/blocks/' + encodeURIComponent(name),
        null,
        blocked.value.includes(name) ? 'DELETE' : 'PUT',
      )
    } catch (e) {
      table.log(e.message)
      return
    }
  }
  blocked.value = blocked.value.includes(name)
    ? blocked.value.filter((n) => n !== name)
    : [...blocked.value, name]
  localStorage.setItem(blockKey, JSON.stringify(blocked.value))
  close()
}
function ignore(i) {
  players[i].ignored = !players[i].ignored
  close()
}
const channels = computed(() =>
  me.status && me.status !== 'active'
    ? ['all']
    : teams.value
      ? ['all', 'team']
      : [
          'all',
          ...players.flatMap((p, i) =>
            p.self ||
            p.botModel === 'local/go' ||
            (p.status && p.status !== 'active') ||
            blocked.value.includes(p.name)
              ? []
              : ['p' + i],
          ),
        ],
)
const chatInput = ref(null)
function talk(i) {
  close()
  if (!teams.value) {
    channel.value = 'p' + i
  } else if (players[i].team === me.team) {
    channel.value = 'team'
  } else {
    channel.value = 'all'
    message.value = '@' + players[i].name + ': ' + message.value
  }
  chatInput.value?.focus()
}
const talksToAI = computed(
  () =>
    (channel.value.startsWith('p') && players[+channel.value.slice(1)]?.botModel) ||
    (channel.value === 'team' &&
      players.some((p) => p.team === me.team && p.botModel && p.botModel !== 'local/go')) ||
    message.value.startsWith('@Бот '),
)
function changeChannel() {
  const list = channels.value
  channel.value = list[(list.indexOf(channel.value) + 1) % list.length]
}
watch(channels, (list) => {
  if (!list.includes(channel.value)) channel.value = 'all'
})
async function send() {
  if (!message.value.trim()) return
  if ((await table.send(message.value.trim(), channel.value)) === false) return
  message.value = ''
}
const visible = computed(() =>
  props.replay
    ? game.messages
    : game.messages.filter(
        (m) =>
          !m.chat ||
          ((!m.recipients || m.recipients.includes(self)) &&
            (m.player == null
              ? options.spectators && !blocked.value.includes(m.name)
              : !players[m.player].ignored && !blocked.value.includes(players[m.player].name))),
      ),
)
function contract(i) {
  close()
  table.contract(i)
  if (!game.deal) table.log('Договор можно предложить до броска кубиков в свой ход.', null)
}
function owner(f) {
  const d = game.deal
  return d?.future && d.selected.includes(f.index)
    ? d.parties.find((id) => id !== f.owner)
    : f.owner
}
const tokenPositions = computed(() =>
  players.map((p, id) => {
    const i = p.position
    if (p.status && p.status !== 'active') return { display: 'none' }
    if (i === 10)
      return jailToken(
        players.filter((x) => !x.status || x.status === 'active'),
        p,
      )
    const side = Math.floor(i / 10)
    const along = i % 10 ? 127.5 + ((i % 10) - 1) * 55 : 50
    const x = [along, 645, 695 - along, 50][side]
    const y = [50, along, 645, 695 - along][side]
    const peers = players.filter(
      (other) => other.position === i && (!other.status || other.status === 'active'),
    )
    const slot = peers.indexOf(p)
    const spread = i % 10 ? 12 : 17
    const offsets =
      peers.length === 1
        ? [[0, 0]]
        : [
            [-1, -1],
            [1, 1],
            [1, -1],
            [-1, 1],
            [0, 0],
          ]
    const [dx, dy] = offsets[slot]
    return {
      top: y - 15 + dy * spread + 'px',
      left: x - 15 + dx * spread + 'px',
      transform: peers.length > 2 ? 'scale(.68)' : undefined,
      zIndex: id === game.turn ? 5 : 4,
    }
  }),
)
let ticker
let audio
function sound() {
  if (!audio || options.sound === 'Выключены') return
  const tone = audio.createOscillator(),
    gain = audio.createGain()
  tone.frequency.value = game.phase === 'moving' ? 380 : 620
  gain.gain.setValueAtTime(options.sound === 'Громкие' ? 0.05 : 0.012, audio.currentTime)
  gain.gain.exponentialRampToValueAtTime(0.0001, audio.currentTime + 0.09)
  tone.connect(gain).connect(audio.destination)
  tone.start()
  tone.stop(audio.currentTime + 0.1)
}
function enableAudio() {
  if (window.AudioContext && !audio) audio = new AudioContext()
}
watch(() => players.map((p) => p.position), sound)
watch(
  () => game.turn,
  () => {
    close()
    sound()
  },
)
function fullscreen() {
  if (document.fullscreenElement) document.exitFullscreen()
  else document.documentElement.requestFullscreen?.()
}
const selection = shallowRef(null)
function close() {
  selection.value = null
  helper.value = false
  game.deal = null
}
function selectField(index, field) {
  if (mine.value && game.phase === 'speedChoice' && game.portal?.includes(index)) {
    close()
    return table.dispatch({ type: 'jump', fieldIndex: index })
  }
  if (game.deal) return table.toggleField(field)
  helper.value = false
  selection.value =
    selection.value?.field === field && selection.value.index === index ? null : { index, field }
}
function selectPlayer(player) {
  close()
  if (player != null) selection.value = { player }
}
function onKey(event) {
  if (event.key === 'Escape') close()
}

// Keep the archive's coordinates in one coordinate system, including the price tags.
const scale = ref(1)
function fitBoard() {
  scale.value = Math.min(
    window.innerWidth / (self === -1 ? 973 : 929),
    (window.innerHeight - (props.replay ? 106 : 0)) / 739,
  )
}
onMounted(() => {
  // Leave room to scroll the oldest line below the floating actions.
  panelObserver = new ResizeObserver(() => {
    const el = chat.value
    const previousHeight = el.scrollHeight
    const previousTop = el.scrollTop
    el.style.setProperty('--panel-height', panels.value.offsetHeight + 'px')
    if (following) followLatest()
    else el.scrollTop = previousTop + el.scrollHeight - previousHeight
  })
  panelObserver.observe(panels.value)
  panelObserver.observe(lines.value)
  followLatest()
  if (apiBase && !props.replay)
    request('/blocks')
      .then((names) => {
        blocked.value = names
      })
      .catch(() => {})
  if (!props.replay) ticker = setInterval(table.tick, 50)
  window.addEventListener('keydown', onKey)
  fitBoard()
  window.addEventListener('resize', fitBoard)
})
onUnmounted(() => {
  panelObserver.disconnect()
  clearInterval(ticker)
  audio?.close()
  window.removeEventListener('resize', fitBoard)
  window.removeEventListener('keydown', onKey)
})
</script>

<template>
  <main
    class="game-layout"
    :style="replay ? { height: 'calc(100% - 106px)' } : null"
    :class="{ calm: options.calm, 'is-replay': replay }"
    @pointerdown.once="!replay && enableAudio()"
    @click="close"
  >
    <div
      class="table"
      :style="{ transform: 'scale(' + scale + ')', width: self === -1 ? '973px' : undefined }"
    >
      <WinMeter
        :finished="game.phase === 'finished'"
        v-if="self === -1"
        :players="players"
        :teams="game.teams"
        :forecast="replay ? evaluation?.forecast : game.forecast"
        :unavailable="evaluation?.unavailable"
      />
      <div class="table-body">
        <BoardPlayers
          :inert="replay"
          :key="route.params.roomId"
          @surrender="surrender"
          :players="players"
          :teams="teams"
          :timers="
            initial
              ? !!game.deadline && !['chance', 'dice', 'moving', 'wheelResult'].includes(game.phase)
              : timers
          "
          :game="game"
          :blocked="blocked"
          @contract="contract"
          @talk="talk"
          @block="block"
          @ignore="ignore"
          :active="selection?.player"
          @select="selectPlayer"
        />
        <div class="table-body-board">
          <div class="table-body-board-fields" :inert="replay">
            <div
              v-for="(field, i) in board"
              :key="i"
              class="table-body-board-fields-one"
              :mnpl-owner="owner(field)"
              :mnpl-mortgaged="field.mortgaged ? 1 : null"
              :class="{
                offered: offeredFields?.includes(i),
                available: table.tradable(field),
                destination:
                  game.phase === 'portal'
                    ? target === i
                    : (mine || replay) && game.portal?.includes(i),
              }"
              role="button"
              tabindex="0"
              :aria-label="field.name"
              :mnpl-selected="
                selection?.field
                  ? Number(
                      selection.index === i ||
                        (field.group && field.group === selection.field.group) ||
                        false,
                    )
                  : null
              "
              @click.stop="selectField(i, field)"
              @keydown.enter.stop="selectField(i, field)"
              @keydown.space.prevent.stop="selectField(i, field)"
              :mnpl-corner="i % 10 === 0 ? i / 10 : null"
              :mnpl-line="i % 10 ? Math.floor(i / 10) : null"
              :mnpl-group="field.group"
              :mnpl-special="!field.price && i !== 0 && i !== 10 ? 1 : null"
            >
              <div
                v-if="field.price"
                class="table-body-board-fields-one-label"
                :mnpl-currency="field.multipliers && field.owner != null ? 'x' : null"
              >
                <div>{{ money(table.rent(field)) }}</div>
              </div>
              <div class="table-body-board-fields-one-body">
                <div
                  v-if="field.logo || field.image"
                  :class="{ modifier: field.image }"
                  class="_logo"
                  :style="{
                    backgroundImage: 'url(' + (field.image || '/board/' + field.logo) + ')',
                  }"
                ></div>
                <template v-else>
                  <div
                    class="_jail-visit"
                    role="button"
                    tabindex="0"
                    :aria-label="visiting.name"
                    @click.stop="selectField(i, visiting)"
                    @keydown.enter.stop="selectField(i, visiting)"
                    @keydown.space.prevent.stop="selectField(i, visiting)"
                  ></div>
                  <div class="_jail-cell"><div></div></div>
                </template>
              </div>
              <div v-if="field.price" class="table-body-board-fields-one-level">
                <span
                  v-for="n in field.level === 5 ? 1 : field.level"
                  :key="n"
                  :class="field.level === 5 ? '_big' : '_small'"
                ></span>
              </div>
              <div v-if="field.mortgaged" class="table-body-board-fields-one-mortgaged">
                <div :class="{ _shake: field.mortgageTurns === 1 && field.owner === self }">
                  <span v-if="field.mortgageTurns">{{ field.mortgageTurns }}</span>
                </div>
              </div>
            </div>
          </div>
          <div class="table-body-board-center">
            <div class="board-panels" ref="panels" :inert="replay">
              <div
                v-if="
                  game.phase === 'roll' &&
                  (activePlayer.reverse ||
                    activePlayer.bail ||
                    activePlayer.discount ||
                    activePlayer.shield ||
                    activePlayer.skip)
                "
                class="watching"
              >
                <span v-if="activePlayer.reverse">Ход назад</span
                ><span v-if="activePlayer.bail">Адвокат</span
                ><span v-if="activePlayer.discount">Покупка −{{ activePlayer.discount }}%</span
                ><span v-if="activePlayer.shield">Аренда −{{ activePlayer.shield }}k</span
                ><span v-if="activePlayer.skip">Пропуск</span>
              </div>
              <div v-if="matchClock" class="watching">
                <span>До конца партии</span><strong>{{ matchClock }}</strong>
              </div>
              <section v-if="game.phase === 'speedChoice'" class="result">
                <strong>{{ game.speed === 'bus' ? 'Автобус' : 'Трипл!' }}</strong>
                <p>
                  {{
                    mine ? 'Выберите подсвеченное поле' : players[game.turn].name + ' выбирает поле'
                  }}
                </p>
                <div v-if="game.speed === 'bus'" class="TableAction-buttons">
                  <button
                    v-for="k in game.portal"
                    :key="k"
                    :disabled="!mine"
                    @click="table.dispatch({ type: 'jump', fieldIndex: k })"
                  >
                    {{ board[k].name }}
                  </button>
                </div>
              </section>
              <div v-if="!replay && self === -1 && game.phase !== 'finished'" class="watching">
                <span>Наблюдение · {{ game.viewers?.length ?? 0 }}</span>
                <span>Ход: {{ players[game.turn].name }}</span>
              </div>
              <TableCorner
                v-if="
                  ['roulette', 'wheelResult', 'portal', 'portalOffer', 'jackpot'].includes(
                    game.phase,
                  ) && !helper
                "
                :game="game"
                :progress="replay ? progress : undefined"
                @highlight="target = $event"
                @action="table.dispatch"
              />
              <div
                v-if="
                  (mine && game.phase === 'roll') ||
                  game.phase === 'bankruptcy' ||
                  ((mine || replay) && ['buy', 'rent', 'debt'].includes(game.phase)) ||
                  game.auction
                "
                class="TableAction"
                :inert="game.offline || game.busy"
                v-show="!helper && !game.deal"
              >
                <section v-if="game.phase === 'bankruptcy'" class="bankruptcy" role="status">
                  <div class="TableAction-top-title">
                    {{
                      mine
                        ? 'Банкротство'
                        : activePlayer.name + (replay ? ' · Банкротство' : ' должен оплатить долг')
                    }}
                  </div>
                  <div class="TableAction-top-text">
                    {{ game.payment.name }} · {{ money(game.payment.fee) }}k →
                    {{ game.payment.owner < 0 ? 'Банк' : players[game.payment.owner].name }}
                  </div>
                  <template v-if="mine || replay">
                    <p>
                      Даже после продажи всех построек и залога недвижимости денег не хватит для
                      погашения долга.
                    </p>
                    <dl>
                      <dt>Необходимо заплатить</dt>
                      <dd>{{ money(game.payment.fee) }}k</dd>
                      <dt>Доступно средств</dt>
                      <dd>{{ money(game.payment.available) }}k</dd>
                      <dt>Не хватает</dt>
                      <dd>{{ money(game.payment.fee - game.payment.available) }}k</dd>
                    </dl>
                    <div v-if="mine && !replay" class="TableAction-buttons">
                      <button :disabled="game.busy || game.offline" @click.stop="surrender">
                        Сдаться
                      </button>
                    </div>
                  </template>
                </section>
                <template v-else-if="replay && !game.auction">
                  <div class="TableAction-top">
                    <div class="TableAction-top-title">
                      <strong :class="'_color_player_' + game.turn + '_color'">{{
                        activePlayer.name
                      }}</strong>
                      ·
                      {{
                        game.phase === 'buy'
                          ? 'Покупка'
                          : game.phase === 'rent'
                            ? 'Оплата аренды'
                            : 'Платёж банку'
                      }}
                    </div>
                    <div class="TableAction-top-text" v-if="game.phase === 'buy'">
                      {{ board[activePlayer.position].name }} ·
                      {{ money(game.purchasePrice || board[activePlayer.position].price) }}k
                    </div>
                    <div class="TableAction-top-text" v-else-if="game.payment">
                      {{ game.payment.name }} · {{ money(game.payment.fee) }}k
                      <template v-if="game.phase === 'rent'">
                        → {{ players[game.payment.owner].name }}</template
                      >
                      <div v-if="activePlayer.balance < game.payment.fee">
                        Не хватает {{ money(game.payment.fee - activePlayer.balance) }}k
                      </div>
                    </div>
                  </div>
                </template>
                <template v-else-if="game.phase === 'roll'">
                  <div class="TableAction-top">
                    <div class="TableAction-top-title">Ваш ход!</div>
                    <div class="TableAction-top-text">
                      <div>
                        {{
                          me.jail
                            ? 'Вы в тюрьме. Попыток выбросить дубль: ' + me.jail
                            : 'Мы болеем за вас!'
                        }}
                      </div>
                    </div>
                  </div>
                  <div class="TableAction-buttons">
                    <button @click="table.roll">Бросить кубики</button
                    ><button v-if="me.jail" :disabled="me.balance < 500" @click="table.release">
                      Выйти за 500k
                    </button>
                  </div>
                </template>
                <template v-else-if="game.phase === 'buy'">
                  <div class="TableAction-top">
                    <div class="TableAction-top-title">Покупаем?</div>
                    <div class="TableAction-top-text">
                      <div>
                        {{
                          game.modeId === 'retro'
                            ? 'При отказе компания останется свободной.'
                            : 'Если вы откажетесь от покупки, то поле будет выставлено на общий аукцион.'
                        }}
                      </div>
                    </div>
                  </div>
                  <div class="TableAction-buttons">
                    <button
                      :disabled="me.balance < (game.purchasePrice || board[me.position].price)"
                      @click="table.buy"
                    >
                      Купить за {{ money(game.purchasePrice || board[me.position].price) }}k</button
                    ><button
                      v-if="game.modeId === 'retro'"
                      @click="table.dispatch({ type: 'declineBuy' })"
                    >
                      Отказаться</button
                    ><button v-else @click="table.auction">На аукцион</button>
                  </div>
                </template>
                <template v-else-if="game.payment">
                  <div class="TableAction-top" role="status">
                    <div class="TableAction-top-title">
                      {{ game.phase === 'debt' ? 'Платёж банку' : 'Оплата аренды' }}
                    </div>
                    <div class="TableAction-top-text">
                      <div v-if="game.phase === 'debt'">
                        {{ game.payment.name }} · {{ money(game.payment.fee) }}k
                      </div>
                      <div v-else>
                        Вы попали на {{ game.payment.name }}. Владелец поля —
                        <strong :class="'_color_player_' + game.payment.owner + '_color'">{{
                          players[game.payment.owner].name
                        }}</strong
                        >.
                      </div>
                      <div v-if="me.balance < game.payment.fee">
                        Не хватает {{ money(game.payment.fee - me.balance) }}k. Можно заложить
                        недвижимость или продать постройки до оплаты.
                      </div>
                    </div>
                  </div>
                  <div class="TableAction-buttons">
                    <button
                      :disabled="!!initial && me.balance < game.payment.fee"
                      @click="table.payRent"
                    >
                      Заплатить {{ money(game.payment.fee) }}k
                    </button>
                  </div>
                </template>
                <template v-else-if="game.auction">
                  <div class="TableAction-top-title">Аукцион · {{ game.auction.field.name }}</div>
                  <div class="TableAction-top-text">
                    <div v-if="game.auction.leader != null">
                      Лидирует {{ players[game.auction.leader].name }} ·
                      {{ money(game.auction.price - (game.auctionStep ?? 100)) }}k
                    </div>
                    <div v-if="game.auction.queue[0] !== self">
                      Ходит {{ players[game.auction.queue[0]].name }} · ставка
                      {{ money(game.auction.price) }}k
                    </div>
                  </div>
                  <div v-if="game.auction.queue[0] === self" class="TableAction-buttons">
                    <button :disabled="me.balance < game.auction.price" @click="table.bid(true)">
                      Ставка {{ money(game.auction.price) }}k</button
                    ><button @click="table.bid(false)">Отказаться</button>
                  </div>
                </template>
              </div>
              <section v-if="game.phase === 'finished'" class="result">
                <strong>{{
                  game.winningTeams?.length > 1
                    ? 'Равный капитал'
                    : won(me.team)
                      ? 'Победа!'
                      : 'Игра завершена'
                }}</strong>
                <div>
                  Победители:
                  {{
                    players
                      .filter((p) => won(p.team))
                      .map((p) => p.name)
                      .join(', ')
                  }}
                </div>
                <RouterLink to="/games">Выйти в лобби</RouterLink>
              </section>
              <section v-if="!replay && game.tradeParties" class="result">
                <strong
                  >{{ players[game.tradeParties[0]].name }} предлагает договор игроку
                  {{ players[game.tradeParties[1]].name }}</strong
                >
              </section>
              <section v-else-if="!replay && game.offer" class="result">
                <strong
                  >Договор: {{ players[game.offer.from].name }} →
                  {{ players[game.offer.to].name }}</strong
                >
                <div v-for="(side, k) in [game.offer.give, game.offer.receive]" :key="k">
                  {{ k ? 'Взамен' : 'Предложено' }}: {{ money(side.cash) }}k
                  {{ side.fields.map((i) => board[i].name).join(', ') }}
                </div>
                <div v-if="game.offer.to === self" class="TableAction-buttons">
                  <button @click="table.dispatch({ type: 'accept', tradeId: game.offer.id })">
                    Принять
                  </button>
                  <button @click="table.dispatch({ type: 'decline', tradeId: game.offer.id })">
                    Отклонить
                  </button>
                </div>
                <div v-else-if="game.offer.from === self" class="TableAction-buttons">
                  <button @click="table.dispatch({ type: 'cancelTrade', tradeId: game.offer.id })">
                    Отозвать предложение
                  </button>
                </div>
              </section>
              <div v-if="game.error" class="notice" role="alert" @click="game.error = ''">
                {{ game.error }} ×
              </div>
            </div>
            <div
              ref="chat"
              class="table-body-board-chat"
              :class="{ obscured: helper }"
              tabindex="0"
              role="region"
              aria-label="Журнал игры"
              @scroll.passive="trackScroll"
            >
              <div ref="lines" class="chat-lines">
                <div
                  v-for="(m, i) in visible"
                  :key="m.id ?? i"
                  v-memo="[m, m.text, reviews?.[m.version]]"
                  class="table-body-board-chat-message"
                >
                  <MoveGrade
                    v-if="
                      replay &&
                      reviews?.[m.version]?.review &&
                      visible[i - 1]?.version !== m.version
                    "
                    :review="reviews[m.version].review"
                  />
                  <span v-if="m.channel !== 'all'" class="recipient"
                    >{{
                      m.channel === 'team' ? 'Команде' : '→ ' + players[m.channel.slice(1)].name
                    }}
                    ·
                  </span>
                  <span v-if="m.player == null && m.name" class="recipient"
                    >Зритель · {{ m.name }}:
                  </span>
                  <span v-if="m.player != null" :class="'_color_player_' + m.player + '_color'"
                    >{{ players[m.player].name }}{{ m.chat ? ': ' : ' ' }}</span
                  >{{ m.text }}
                </div>
              </div>
            </div>
            <div v-if="!replay" class="table-body-board-chatbottom">
              <div
                class="_channel"
                :mnpl-ch="channel"
                role="button"
                tabindex="0"
                @click="changeChannel"
                @keydown.enter="changeChannel"
              >
                <span v-if="channel.startsWith('p')">{{ players[channel.slice(1)].name }}</span>
              </div>
              <div class="_input">
                <input
                  v-model="message"
                  ref="chatInput"
                  maxlength="200"
                  :placeholder="talksToAI ? 'Сообщение для ИИ · ApiMira' : 'Введите сообщение'"
                  :title="
                    talksToAI
                      ? 'Сообщение передаётся модели через ApiMira. Не отправляйте личные данные.'
                      : ''
                  "
                  @keydown.enter.prevent="send"
                  @keydown.tab.prevent="changeChannel"
                />
                <div class="emotes-button ion-happy-outline" @click="message += ' 🙂'"></div>
              </div>
              <RouterLink
                v-if="initial && (me.status !== 'active' || game.phase === 'finished')"
                to="/games"
                title="Выйти из игры"
                class="leave"
                >Выйти</RouterLink
              >
              <div class="_fullscreen" title="Полный экран" @click="fullscreen"></div>
              <div
                class="_helper"
                :class="{ open: helper }"
                title="Статистика и настройки"
                @click.stop="helper ? close() : (close(), (helper = true))"
              ></div>
            </div>
          </div>
          <TableDice
            v-if="game.phase === 'dice'"
            :dice="game.dice"
            :replay-progress="replay ? (paused && progress === 0 ? 1 : progress) : undefined"
          />
          <TableContract v-if="game.deal || replayOffer" :table="table" :offer="replayOffer" />
          <TableHelper
            v-if="helper"
            :game="game"
            :room="room"
            :options="options"
            @option="(k, v) => (options[k] = v)"
          />
          <Transition name="chance">
            <button
              v-if="game.chance"
              class="chance"
              :disabled="!mine || replay || game.offline || game.busy"
              @click.stop="mine && table.dismiss()"
            >
              <img src="/board/chance.png" alt="" /><span>Шанс</span
              ><strong>{{ game.chance.text }}</strong
              ><b
                v-if="game.chance.amount && ['cash', 'repair'].includes(game.chance.effect)"
                :class="{ loss: game.chance.amount < 0 }"
                >{{ game.chance.amount > 0 ? '+' : '' }}{{ money(game.chance.amount) }}k</b
              >
            </button>
          </Transition>
          <BoardFieldCard
            v-if="replay && game.managedField != null"
            :field="board[game.managedField]"
            :index="game.managedField"
            :owner="players[board[game.managedField].owner]?.name"
            :mortgage-term="game.mortgageTerm"
            :actions="[]"
            readonly
          />
          <BoardFieldCard
            v-else-if="selection?.field"
            :field="selection.field"
            :mortgage-term="game.mortgageTerm"
            :index="selection.index"
            :owner="players[selection.field.owner]?.name"
            :actions="table.actions(selection.field)"
            @manage="table.manage(selection.field, $event)"
            @close="close"
          />
          <div class="table-body-board-tokens">
            <div
              v-for="(player, i) in players"
              :key="i"
              :mnpl-index="i"
              :mnpl-position="player.position"
              class="_animated"
              :style="tokenPositions[i]"
            ></div>
          </div>
        </div>
      </div>
    </div>
    <div v-if="!replay && game.offline" class="offline" role="status">
      <div>
        <svg viewBox="0 0 64 54">
          <path
            d="M4 15Q30 -5 56 15M13 25Q30 11 47 25M22 35Q30 28 38 35M30 45v1M55 27v10M55 46v1"
          /></svg
        >Соединение потеряно. Переподключение…
      </div>
    </div>
  </main>
</template>

<style scoped src="@/assets/css/table-new.css"></style>
<style scoped>
.offline {
  pointer-events: none;
  position: fixed;
  inset: 0;
  z-index: 90;
  box-shadow:
    inset 0 0 70px #ffb52899,
    inset 0 0 0 3px #ffb528;
  display: grid;
  place-items: center;
  text-align: center;
  color: #ffbe38;
  text-shadow: 0 1px 5px #000;
}
.offline svg {
  display: block;
  width: 90px;
  fill: none;
  stroke: currentColor;
  stroke-width: 6;
  stroke-linecap: round;
  margin: 10px auto;
  filter: drop-shadow(0 1px 5px #0006);
}
.result {
  background: var(--color-block-bg);
  color: var(--color-font);
  padding: 15px;
  line-height: 1.6;
  border-radius: 5px;
}
.watching {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 10px;
  margin-bottom: 6px;
  background: #343b40;
  color: #d6deea;
  border-radius: 5px;
  font-size: 13px;
}
.notice {
  color: #ffcb6b;
  background: #262c2f;
  cursor: pointer;
}
.leave {
  color: white;
  font-size: 13px;
  margin: 0 6px;
}
.calm .table {
  filter: saturate(0.6);
}
.table-body-board-tokens > div._animated {
  transition-duration: 125ms;
}
.table-body-board-fields-one.available {
  box-shadow: inset 0 0 5px white;
  outline: 2px dashed #fff;
  outline-offset: -4px;
}
.table-body-board-fields-one.offered {
  outline: 3px solid #8cc152;
  outline-offset: -3px;
}
.table-body-board-fields-one.destination {
  outline: 4px solid #9a7bea;
  outline-offset: -4px;
  box-shadow: 0 0 14px #9a7bea;
}
.TableAction-buttons button {
  font: inherit;
  border: 0;
  border-radius: 5px;
  color: inherit;
}
.TableAction-buttons button:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.bankruptcy p {
  margin: 12px 0;
  line-height: 1.4;
  font-size: 14px;
}
.bankruptcy dl {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 7px;
  margin: 0;
  padding: 11px 13px;
  background: #98a2ae16;
  border-radius: 6px;
  font-size: 14px;
}
.bankruptcy dd {
  margin: 0;
  text-align: right;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.bankruptcy dl > :nth-last-child(-n + 2) {
  color: #da4553;
  font-weight: 600;
}
.bankruptcy .TableAction-buttons > button:first-child {
  background: #da4553;
}
.bankruptcy .TableAction-buttons > button:first-child:hover {
  background: #c93746;
}
.board-panels {
  position: absolute;
  inset: 8px 8px auto;
  z-index: 3;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.is-replay .board-panels {
  pointer-events: none;
}
.table-body-board-chat {
  flex: 1 1 0;
  min-height: 0;
  overflow: auto;
  overflow-anchor: none;
  overscroll-behavior: contain;
  scrollbar-gutter: stable;
  touch-action: pan-y;
  scrollbar-width: thin;
  scrollbar-color: #586369 transparent;
}
.table-body-board-chat::before {
  content: '';
  flex: 0 0 var(--panel-height, 0px);
}
.chat-lines {
  flex: none;
  margin-top: auto;
}
.table-body-board-chat.obscured {
  visibility: hidden;
}
.table-body-board-center .TableAction {
  position: relative;
  margin: 0 0 8px;
  width: 100%;
}
.recipient {
  font-size: 12px;
  color: #b8c2ce;
}
._helper.open {
  transform: rotate(180deg);
}
.chance {
  position: absolute;
  z-index: 15;
  top: 210px;
  left: 184px;
  width: 327px;
  min-height: 255px;
  display: grid;
  justify-items: center;
  gap: 12px;
  padding: 24px;
  border: 0;
  border-radius: 12px;
  background: var(--color-block-bg);
  color: var(--color-font);
  box-shadow: 0 12px 50px #0009;
  cursor: pointer;
  font: inherit;
}
.chance:disabled {
  opacity: 1;
  cursor: default;
}
.chance img {
  height: 68px;
}
.chance span {
  font-weight: 600;
  letter-spacing: 3px;
  text-transform: uppercase;
  color: #8cc152;
}
.chance strong {
  font-size: 19px;
}
.chance b {
  font-size: 28px;
  color: #37bc9d;
}
.chance b.loss {
  color: #da4553;
}
.chance-enter-active,
.chance-leave-active {
  transition:
    opacity 0.32s,
    transform 0.32s ease;
}
.chance-enter-from,
.chance-leave-to {
  transform: translateY(45px);
  opacity: 0;
}
.game-layout {
  inset: 0;
  width: 100%;
  height: 100%;
}
.table,
.table-body {
  width: 929px;
  height: 739px;
}
.table-body {
  position: absolute;
  inset: 0;
}
.table-body-board-fields-one {
  cursor: pointer;
}
.table-body-board-fields-one ._logo.modifier {
  background-size: 82%;
}

.emotes-button {
  display: grid;
  place-items: center;
  height: 100%;
  font-size: 24px;
}
</style>

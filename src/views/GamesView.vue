<script setup>
import ShareLink from '@/components/ShareLink.vue'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { auth } from '@/stores/auth'
import { useChatFold } from '@/stores/chatFold'
import GameRoomMembers from '@/components/GameRoomMembers.vue'
import RoomOptionPicker from '@/components/RoomOptionPicker.vue'
import { defaultTurnSeconds, turnSecondsOptions } from '@/assets/turnTimer'
import RoomCodeJoin from '@/components/RoomCodeJoin.vue'
import { apiBase, request, closeGameRoom, startGameRoom } from '@/mocks/api'
import { roomSeats } from '@/mocks/roomSeats'
import {
  chatMessages,
  chatOnline,
  createRoom,
  gameModes as allModes,
  loadGamesPage,
  postChatMessage,
  rooms,
} from '@/mocks/games'

const router = useRouter()
const invite = computed(() => {
  const value = router.currentRoute.value.query.invite
  return typeof value === 'string' && /^[a-z0-9]{4}$/i.test(value) ? value.toUpperCase() : ''
})
const networkModes = {
  competitive: allModes.find((m) => m.id === 'competitive').description[0].text,
  regular: 'Классические правила игры.',
  timed: 'Победа по суммарному капиталу после окончания времени.',
  speeddie:
    'С 7-го раунда — быстрый кубик: 1–3, автобус или экспресс. Трипл переносит на любое поле. Застройка неравномерная. Через 45 минут нет дохода за круг.',
  disposition:
    'Трое игроков, по 25 000k за вычетом стоимости компаний. Быстрый кубик с 7-го раунда. Строительство в монополиях без лимита до первой продажи, залог на 7 ходов.',
  'rearrange-v3': 'Компании перемешаны. Можно строить без монополии.',
  retro:
    'Поле с бонусами и штрафами, без аукционов и лимита залога. Через 45 минут нет выплат за круг, с 75-й минуты налог 2 000k, с 90-й — 4 000k.',
}
const gameModes = apiBase
  ? Object.entries(networkModes).map(([id, text]) => ({
      ...allModes.find((m) => m.id === id),
      description: [{ text }],
    }))
  : allModes
      .filter((m) => m.id !== 'timed')
      .sort((a, b) => Number(a.id === 'retro') - Number(b.id === 'retro'))
const selectedModeId = ref('regular')
const dialogOpen = ref(false)
const currentRoom = ref(null)
const roomForm = ref(defaultSettings())
function defaultSettings() {
  return {
    private: false,
    autostart: false,
    players: 3,
    teams: false,
    timers: true,
    turnSeconds: selectedModeId.value === 'regular' ? 90 : defaultTurnSeconds,
    corner: 0,
  }
}
const roomIconByCorner = ['park', 'roulette', 'jackpot', 'wormhole']
const cornerOptions = [0, 1, 2, 3]
const competitiveQueueCount = ref(0)
const waitingForMatch = ref(false)
let nextQueueCheck = 0
const messageInput = ref('')
const messageField = ref(null)
const chatHistory = ref(null)
const { chat, chatCollapsed, layoutCollapsed, toggleChat } = useChatFold()

const busy = ref(false)
const savingRoom = ref(false)
const error = ref('')
const chatError = ref('')
const selectedMode = computed(() => gameModes.find((mode) => mode.id === selectedModeId.value))
const waitingRooms = computed(() =>
  rooms.value.filter((room) => room.id !== currentRoom.value?.id && room.status !== 'started'),
)
const currentSeats = computed(() => {
  const room = currentRoom.value
  if (!room) return []
  if (apiBase && canEditRoom(room) && room.status === 'waiting' && !room.settings.teams) {
    const occupied = room.players.filter((p) => !p.slot)
    return [
      ...occupied,
      ...Array.from({ length: Math.max(0, roomForm.value.players - occupied.length) }, () => ({
        slot: 'join',
      })),
    ]
  }
  return apiBase || room.status === 'started'
    ? room.players
    : roomSeats(room.players, roomForm.value)
})

let poll,
  saveSettings,
  disposed = false,
  refreshing = false
const codeError = ref('')
const networkError = ref('')
const liveTables = ref([])
const leaders = ref([])
let nextLeaderboard = 0
async function refresh() {
  if (disposed || refreshing || busy.value) return
  refreshing = true
  try {
    await loadGamesPage()
    if (disposed || busy.value) return
    if (apiBase && auth.user) {
      if (Date.now() >= nextQueueCheck) {
        const queue = await request('/matchmaking')
        if (!busy.value && !disposed) {
          competitiveQueueCount.value = queue.count
          waitingForMatch.value = queue.waiting
          if (queue.waiting) await request('/matchmaking', {}, 'PUT')
        }
        nextQueueCheck = Date.now() + 7000
      }
      liveTables.value = await request('/tables')
      if (Date.now() >= nextLeaderboard) {
        leaders.value = await request('/leaderboard')
        nextLeaderboard = Date.now() + 30000
      }
    }
    if (disposed || busy.value) return
    const previous = currentRoom.value
    const room = rooms.value.find((r) =>
      apiBase ? auth.user && r.players.some((p) => p.id === auth.user.id) : canEditRoom(r),
    )
    if (previous && room?.id === previous.id && room.revision < previous.revision) return
    if (savingRoom.value && previous && (!room || room.id !== previous.id)) return
    currentRoom.value = room ?? null
    if (room && room.id !== previous?.id) roomForm.value = { ...room.settings }
    networkError.value = ''
  } catch (e) {
    networkError.value = e.message
  } finally {
    refreshing = false
  }
}
onMounted(() => {
  refresh()
  if (apiBase) poll = setInterval(refresh, 2000)
})
onUnmounted(() => {
  disposed = true
  clearInterval(poll)
  clearTimeout(saveSettings)
})
let inFlight = false
function changed(room) {
  return Object.keys(room.settings).some((k) => room.settings[k] !== roomForm.value[k])
}
async function syncSettings() {
  if (inFlight || disposed) return
  const room = currentRoom.value
  if (!room || !canEditRoom(room) || room.status !== 'waiting' || !changed(room)) {
    savingRoom.value = false
    return
  }
  inFlight = true
  const sent = { ...roomForm.value }
  try {
    const result = await request('/rooms/' + room.id, sent, 'PUT')
    if (disposed || currentRoom.value?.id !== room.id) return
    if (result.revision >= currentRoom.value.revision) currentRoom.value = result
    if (result.status === 'started') router.push({ name: 'game', params: { roomId: room.id } })
    error.value = ''
  } catch (e) {
    if (currentRoom.value?.id === room.id) {
      error.value = e.message
      if (Object.keys(sent).every((k) => sent[k] === roomForm.value[k]))
        roomForm.value = { ...currentRoom.value.settings }
    }
  } finally {
    inFlight = false
    scheduleSettings()
  }
}
function scheduleSettings() {
  clearTimeout(saveSettings)
  const room = currentRoom.value
  savingRoom.value = !!(
    apiBase &&
    !disposed &&
    room &&
    canEditRoom(room) &&
    room.status === 'waiting' &&
    (inFlight || changed(room))
  )
  if (savingRoom.value && !inFlight) saveSettings = setTimeout(syncSettings, 180)
}
watch(roomForm, scheduleSettings, { deep: true })
async function changeBot(input, remove = false) {
  const room = currentRoom.value
  if (!room || busy.value || savingRoom.value || !canEditRoom(room)) return
  busy.value = true
  error.value = ''
  try {
    const path = '/rooms/' + room.id + '/bots'
    const updated = remove
      ? await request(path + '/' + encodeURIComponent(input), undefined, 'DELETE')
      : await request(path, { ...input, revision: room.revision })
    if (disposed) return
    currentRoom.value = updated
    rooms.value = rooms.value.map((r) => (r.id === updated.id ? updated : r))
    if (updated.status === 'started') router.push({ name: 'game', params: { roomId: updated.id } })
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
async function join(room, seat, code) {
  if (!apiBase || busy.value || currentRoom.value) return
  if (!auth.user)
    return router.push({ name: 'auth', query: { next: router.currentRoute.value.fullPath } })
  busy.value = true
  try {
    codeError.value = ''
    const joined = code
      ? await request('/rooms/join-by-code', { code })
      : await request('/rooms/' + room.id + '/join', { seat })
    currentRoom.value = joined
    roomForm.value = { ...joined.settings }
    error.value = ''
    if (code && invite.value && !disposed) await router.replace({ name: 'games' })
    if (joined.status === 'started' && !disposed)
      router.push({ name: 'game', params: { roomId: joined.id } })
  } catch (e) {
    if (code) codeError.value = e.message || 'Не удалось подключиться к игре.'
    else error.value = e.message
  } finally {
    busy.value = false
  }
}

function replyToMessage(message) {
  const nick = String(message.nick || '').trim()
  if (!nick || !auth.user) return
  messageInput.value = `${messageInput.value.trimStart()}@${nick} `
  messageField.value?.focus()
}

async function submitChat() {
  if (!messageInput.value.trim() || busy.value) return
  busy.value = true
  chatError.value = ''
  try {
    await postChatMessage(messageInput.value)
    messageInput.value = ''
    await nextTick()
    chatHistory.value?.scrollTo({ top: chatHistory.value.scrollHeight, behavior: 'smooth' })
  } catch (cause) {
    chatError.value = cause.message || 'Не удалось отправить сообщение.'
  } finally {
    busy.value = false
  }
}

async function submitRoom() {
  if (busy.value || currentRoom.value || selectedMode.value?.locked) return
  busy.value = true
  error.value = ''
  try {
    currentRoom.value = await createRoom(selectedModeId.value, roomForm.value)
    roomForm.value = { ...currentRoom.value.settings }
    dialogOpen.value = false
  } catch (cause) {
    error.value = cause.message || 'Не удалось создать игру.'
  } finally {
    busy.value = false
  }
}

function resetCreateOptions() {
  roomForm.value = defaultSettings()
  if (selectedModeId.value === 'timed') roomForm.value.minutes = 30
  if (selectedModeId.value === 'speeddie') roomForm.value.turnSeconds = 30
  if (selectedModeId.value === 'rearrange-v3') roomForm.value.corner = 2
}

function selectGameMode(modeId) {
  if (selectedModeId.value === modeId) return
  selectedModeId.value = modeId
  resetCreateOptions()
}

function setPlayerCount(count) {
  roomForm.value.teams = count === '2x2'
  roomForm.value.players = roomForm.value.teams ? 4 : count
}

async function joinCompetitiveQueue() {
  if (!apiBase) {
    competitiveQueueCount.value++
    dialogOpen.value = false
    return
  }
  busy.value = true
  try {
    const result = await request('/matchmaking', {})
    waitingForMatch.value = result.waiting
    dialogOpen.value = false
    if (result.roomId && !disposed) router.push({ name: 'game', params: { roomId: result.roomId } })
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
    nextQueueCheck = 0
  }
}
async function cancelQueue() {
  busy.value = true
  try {
    await request('/matchmaking', null, 'DELETE')
    waitingForMatch.value = false
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
    nextQueueCheck = 0
  }
}

function openCreateRoom() {
  if (!auth.user) return router.push({ name: 'auth', query: { next: '/games' } })
  if (currentRoom.value) return
  selectedModeId.value = 'regular'
  resetCreateOptions()
  error.value = ''
  dialogOpen.value = true
}

function startRoomSetup() {
  if (!auth.user || busy.value) return
  if (selectedMode.value?.id === 'competitive') {
    joinCompetitiveQueue()
    return
  }

  submitRoom()
}

async function startCurrentRoom() {
  if (!currentRoom.value || busy.value || savingRoom.value) return
  busy.value = true
  error.value = ''
  try {
    clearTimeout(saveSettings)
    const startedRoom = await startGameRoom(currentRoom.value.id, roomForm.value)
    currentRoom.value = startedRoom
    if (!disposed) router.push({ name: 'game', params: { roomId: startedRoom.id } })
    rooms.value = rooms.value.map((room) => (room.id === startedRoom.id ? startedRoom : room))
  } catch (cause) {
    error.value = cause.message
  } finally {
    busy.value = false
  }
}

async function removeRoom(room) {
  clearTimeout(saveSettings)
  try {
    if (apiBase && !canEditRoom(room)) await request('/rooms/' + room.id + '/leave', {})
    else await closeGameRoom(room.id)
  } catch (e) {
    error.value = e.message
    return
  }
  rooms.value = rooms.value.filter((entry) => entry.id !== room.id)
  if (currentRoom.value?.id === room.id) currentRoom.value = null
}

function closeCurrentRoom() {
  if (currentRoom.value) removeRoom(currentRoom.value)
}

function canEditRoom(room) {
  return Boolean(auth.user && room.ownerId === auth.user.id && room.settings)
}

function modifierClass(flag) {
  const classes = {
    jackpot: '_with_jackpot',
    wormhole: '_with_wormhole',
    park: '_with_park',
    roulette: '_with_roulette',
    notimers: '_notimers',
  }
  return classes[flag] || `_${flag}`
}
</script>

<template>
  <svg class="game-modifier-defs" aria-hidden="true" focusable="false">
    <symbol id="game-modifier-vs" viewBox="0 0 30 30">
      <linearGradient id="game-modifier-vs-gradient" x1="0" y1="80%" x2="80%" y2="0">
        <stop offset="0%" stop-color="#9853b4" />
        <stop offset="100%" stop-color="#7e8fee" />
      </linearGradient>
      <g fill="url(#game-modifier-vs-gradient)">
        <path
          d="m13.586 11.465.707-.708L7.89 4.354 4 4l.354 3.89 6.403 6.403.707-.707-6.147-6.147-.212-2.334 2.333.212m18.129 13.886-.707-.707-1.414 1.414-4.203-4.203-.708.707 4.204 4.203-2.122 2.121-4.203-4.203-.707.707 4.203 4.204-1.414 1.414.707.707 2.121-2.122 4.243 4.243 2.121-2.121-4.242-4.243 2.121-2.121zm.707 6.364-.707.707-3.536-3.536.708-.707 3.535 3.536z"
        />
        <path
          d="M25.646 7.89 26 4l-3.89.354L6.554 19.91 5.14 18.496l-.707.707 2.121 2.121-4.242 4.243 2.121 2.121 4.243-4.243 2.121 2.122.707-.707-1.414-1.414L25.646 7.89zM4.433 26.274l-.707-.707 3.535-3.536.708.707-3.536 3.536zm2.828-5.657 15.301-15.3 2.333-.212-.212 2.334-15.3 15.299-2.122-2.121z"
        />
      </g>
    </symbol>
    <symbol id="game-modifier-roulette" viewBox="0 0 52 52">
      <g fill="currentColor">
        <path
          d="M13.64 41.44H3a1 1 0 0 1-1-1.07c1.43-19.94 11.8-23.21 12.24-23.34a1 1 0 0 1 .57 1.92c-.13.04-9.13 3.05-10.73 20.5h8.51c-.05-2.86.34-10.6 5.57-15.32a1 1 0 0 1 1.34 1.48c-5.64 5.1-4.87 14.65-4.86 14.74a1 1 0 0 1-1 1.1z"
        />
        <path
          d="M25.24 25.72H14.55a1 1 0 0 1-1-1V12.56a1 1 0 0 1 1-1h10.69c1.7 0 3.08 1.38 3.08 3.08v8c0 1.7-1.38 3.08-3.08 3.08zm-9.69-2h9.69c.6 0 1.08-.49 1.08-1.08v-8c0-.6-.49-1.08-1.08-1.08h-9.69v10.16z"
        />
        <path
          d="M21.42 32.7c-.44 0-.89-.06-1.33-.17l-5.15-1.3a1 1 0 0 1 .49-1.94l5.15 1.3c1.15.3 2.33-.03 3.18-.86a3.32 3.32 0 0 0 .9-3.17l-.4-1.6a1 1 0 0 1 1.95-.48l.4 1.61a5.3 5.3 0 0 1-1.45 5.06 5.3 5.3 0 0 1-3.74 1.55z"
        />
        <path
          d="M22.07 29.2H22c-3.02-.23-4.08-3.9-4.12-4.06a1 1 0 0 1 1.92-.54c.02.05.77 2.49 2.36 2.61a1 1 0 0 1-.08 2zM14.55 17.86a1 1 0 0 1-.95-.69c-.05-.14-1.01-2.7-6-3.24a1 1 0 1 1 .22-1.99c6.4.7 7.64 4.47 7.69 4.63a1 1 0 0 1-.96 1.3zM23.6 17.61h-5.33a1 1 0 0 1 0-2h5.32a1 1 0 0 1 0 2zM23.6 21.66h-5.33a1 1 0 0 1 0-2h5.32a1 1 0 0 1 0 2z"
        />
        <path
          d="M49 22.4H27.32a1 1 0 0 1-1-1v-5.52a1 1 0 0 1 1-1H49a1 1 0 0 1 1 1v5.52a1 1 0 0 1-1 1zm-20.68-2H48v-3.52H28.32v3.52z"
        />
        <path d="M44.44 16.77a1 1 0 0 1-1-1v-2.83a1 1 0 0 1 2 0v2.83a1 1 0 0 1-1 1z" />
      </g>
    </symbol>
    <symbol id="game-modifier-jackpot" viewBox="0 0 31.36 23.87">
      <path
        d="M20.94 23.87H3a3 3 0 0 1-3-3V3a3 3 0 0 1 3-3h17.94a3 3 0 0 1 3 3v17.87a3 3 0 0 1-3 3zM3 2a1 1 0 0 0-1 1v17.87a1 1 0 0 0 1 1h17.94a1 1 0 0 0 1-1V3a1 1 0 0 0-1-1H3z"
      />
      <path
        d="M18.13 12.7H5.81a3 3 0 0 1-3-3V7.55a3 3 0 0 1 3-3h12.32a3 3 0 0 1 3 3V9.7a3 3 0 0 1-3 3zM5.81 6.55a1 1 0 0 0-1 1V9.7a1 1 0 0 0 1 1h12.32a1 1 0 0 0 1-1V7.55a1 1 0 0 0-1-1H5.81zm20.45 10.31a1 1 0 0 1-1-1v-4.91l3.36-5.08a1 1 0 0 1 1.67 1.1l-3.03 4.58v4.3a1 1 0 0 1-1 1z"
      />
      <circle cx="29.4" cy="6.51" r="1.96" transform="rotate(-56.47 29.4 6.5)" />
      <path
        d="M9.25 12.7a1 1 0 0 1-1-1V5.55a1 1 0 1 1 2 0v6.15a1 1 0 0 1-1 1zm5.44 0a1 1 0 0 1-1-1V5.55a1 1 0 0 1 2 0v6.15a1 1 0 0 1-1 1zm2.58 6.08H6.67a1 1 0 1 1 0-2h10.6a1 1 0 0 1 0 2z"
      />
    </symbol>
    <symbol id="game-modifier-wormhole" viewBox="0 0 100 100">
      <path
        d="M54 14a4 4 0 0 0 0-8 44 44 0 0 0 0 88h2a34 34 0 0 0 0-68h-2a24 24 0 0 0 0 48h2a14 14 0 0 0 0-28h-2a4 4 0 0 0 0 8h2a6 6 0 0 1 0 12h-2a16 16 0 0 1 0-32h2a26 26 0 0 1 0 52h-2a36 36 0 0 1 0-72z"
      />
    </symbol>
    <symbol id="game-modifier-park" viewBox="0 0 160 160">
      <path
        d="M145.51 135.92h-15.37v7h15.37a3.5 3.5 0 1 0 0-7zM51.2 106.55v29.37H26v-3.18c4.8-1.04 9.02-5.08 9.02-11.92 0-6.44-4.48-18.74-11.52-18.74S12 114.38 12 120.82c0 6.84 4.22 10.88 9.01 11.92v3.18H14.5a3.5 3.5 0 1 0 0 7h36.7v8.58a3.5 3.5 0 1 0 7 0v-44.95a39.37 39.37 0 0 1-7 0zm-34.22 14.27c0-5.8 4.16-13.74 6.52-13.74s6.52 7.94 6.52 13.74c0 3.62-1.81 5.8-4.02 6.7v-2.5a2.5 2.5 0 1 0-5 0v2.5c-2.2-.9-4.02-3.08-4.02-6.7zM120.14 120.86v15.06H88.9v-7.18c4.8-1.04 9.02-5.08 9.02-11.92 0-6.44-4.49-18.74-11.52-18.74-7.03 0-11.52 12.3-11.52 18.74 0 6.84 4.22 10.88 9.02 11.92v7.18H61.2v7h58.94v1.33a3.5 3.5 0 1 0 7 0v-23.39a29.5 29.5 0 0 1-7 0zm-40.25-4.04c0-5.8 4.16-13.74 6.52-13.74s6.52 7.94 6.52 13.74c0 3.62-1.82 5.8-4.02 6.7v-4.5a2.5 2.5 0 1 0-5 0v4.5c-2.2-.9-4.02-3.08-4.02-6.7zM54.7 103.21c17.5 0 35.2-12.93 35.2-37.63C89.9 42.21 73.8 5 54.7 5S19.48 42.21 19.48 65.58c0 24.7 17.72 37.63 35.22 37.63zm0-91.21c13.08 0 28.2 32.42 28.2 53.58C82.9 85.34 70.03 95 57.2 96.1V73.25l11.78-11.68a2.5 2.5 0 1 0-3.52-3.55L57.2 66.2V34.57a2.5 2.5 0 1 0-5 0v16.7l-4.53-4.5a2.5 2.5 0 0 0-3.52 3.56l8.04 7.97v20.96L41.02 68.18a2.5 2.5 0 0 0-3.52 3.56l14.7 14.56v9.8C39.39 95 26.5 85.34 26.5 65.58 26.49 44.42 41.62 12 54.69 12zM123.64 117.58c12.6 0 25.38-9.3 25.38-27.04 0-16.55-11.62-42.88-25.38-42.88S98.26 74 98.26 90.54c0 17.75 12.77 27.04 25.38 27.04zm0-62.92c7.73 0 18.38 20.79 18.38 35.88 0 12.47-7.83 18.78-15.88 19.85V92l7.9-7.82a2.5 2.5 0 1 0-3.52-3.55l-4.38 4.34v-9.62a2.5 2.5 0 1 0-5 0V98.11l-4.92-4.87a2.5 2.5 0 0 0-3.52 3.56l8.44 8.35v5.24c-8.06-1.07-15.88-7.37-15.88-19.85 0-15.1 10.65-35.88 18.38-35.88z"
      />
    </symbol>
    <symbol id="game-modifier-notimers" viewBox="18 18 64 64">
      <path
        d="M50 81c-17.1 0-31-13.9-31-31s13.9-31 31-31c1.1 0 2 .9 2 2v11.5c0 1.1-.9 2-2 2s-2-.9-2-2V23c-14 1-25 12.7-25 26.9 0 14.9 12.1 27 27 27s27-12.1 27-27c0-7.2-2.8-14-7.9-19.1-.8-.8-.8-2 0-2.8.8-.8 2-.8 2.8 0 5.9 5.9 9.1 13.7 9.1 22 0 17.1-13.9 31-31 31z"
      />
      <path
        d="M50 52c-.6 0-1.1-.2-1.5-.7-.7-.8-.6-2.1.2-2.8l12.4-10.4c.8-.7 2.1-.6 2.8.2.7.8.6 2.1-.2 2.8L51.3 51.5c-.4.3-.8.5-1.3.5z"
      />
    </symbol>
  </svg>
  <div class="container widther games-page">
    <aside class="block games-top-week" aria-labelledby="games-top-week-title">
      <h2 id="games-top-week-title" class="title title-4">Топ недели</h2>
      <ol v-if="auth.user && leaders.length" class="paragraph leaders">
        <li v-for="(player, i) in leaders" :key="player.nick">
          <span>{{ i + 1 }}</span>
          <RouterLink :to="{ name: 'profile', params: { username: player.nick } }">{{
            player.nick
          }}</RouterLink>
          <strong title="Рейтинг">{{ player.rating }}</strong>
        </li>
      </ol>
      <div v-else-if="auth.user" class="emptylistmessage">
        Пока нет рейтинговых игр на этой неделе.
      </div>
      <div v-else class="emptylistmessage">
        <RouterLink :to="{ name: 'auth', query: { next: '/games' } }">Войдите</RouterLink>, чтобы
        участвовать в недельном соревновании.
      </div>
    </aside>
    <div>
      <div
        ref="chat"
        class="Gchat block block-notrimcontent"
        :class="{ 'is-collapsed': layoutCollapsed }"
      >
        <div class="Gchat-title title title-3">
          Чат
          <span class="_online"
            ><span>{{ chatOnline }}</span> сейчас онлайн</span
          >
          <button
            type="button"
            class="chat-toggle"
            aria-controls="lobby-chat-body"
            :aria-expanded="!chatCollapsed"
            :aria-label="chatCollapsed ? 'Развернуть чат' : 'Свернуть чат'"
            :title="chatCollapsed ? 'Развернуть чат' : 'Свернуть чат'"
            @click="toggleChat"
          ></button>
        </div>
        <div class="Gchat-fold" :inert="chatCollapsed">
          <div id="lobby-chat-body">
            <div class="paragraph Gchat-history">
              <div ref="chatHistory" class="GchatHistory" aria-live="polite">
                <div v-for="message in chatMessages" :key="message.id" class="GchatHistory-one">
                  <div class="GchatHistoryInfo">
                    <span class="_time">{{ message.time }}</span
                    ><button
                      v-if="auth.user"
                      class="_button _reply"
                      type="button"
                      :aria-label="`Ответить пользователю ${message.nick}`"
                      title="Ответить"
                      @click="replyToMessage(message)"
                    ></button>
                  </div>
                  <span
                    ><div class="GchatHistoryUser _render_box">
                      <RouterLink :to="`/profile/${encodeURIComponent(message.nick)}`"
                        ><span class="_nick">{{ message.nick }}</span></RouterLink
                      >
                    </div>
                    <span class="GchatHistory-text GchatHistoryContentMessage"
                      ><span class="formatter">{{ message.text }}</span></span
                    ></span
                  >
                </div>
              </div>
            </div>
            <form v-if="auth.user" class="Gchat-create" @submit.prevent="submitChat">
              <input
                v-model="messageInput"
                class="Gchat-message-input"
                type="text"
                maxlength="500"
                placeholder="Написать сообщение..."
                :disabled="busy"
                aria-label="Сообщение чата"
                ref="messageField"
              /><button class="btn btn-ok" type="submit" :disabled="busy || !messageInput.trim()">
                Отправить
              </button>
            </form>
            <div v-if="chatError" class="games-error">{{ chatError }}</div>
            <div v-if="!auth.user" class="Gchat-login-note">
              <RouterLink to="/auth">Войдите</RouterLink>, чтобы писать в чат.
            </div>
          </div>
        </div>
      </div>
      <div v-if="networkError || (!currentRoom && !dialogOpen && error)" class="games-error">
        {{ networkError || error }}
      </div>
      <div v-if="waitingForMatch && !currentRoom" class="block">
        <div class="title title-4 your-game-title">
          Ищем соперников · Рейтинг {{ auth.user?.rating }}
          <button type="button" class="button" :disabled="busy" @click="cancelQueue">
            Отменить
          </button>
        </div>
      </div>
      <div v-if="currentRoom" class="VueGamesRooms-section _your-game">
        <div class="block block-notrimcontent">
          <div class="title title-3 your-game-title">
            <span class="game-name"
              >Ваша игра
              <code v-if="currentRoom.code" class="room-code" title="Код игры">{{
                currentRoom.code
              }}</code>
              <ShareLink
                v-if="currentRoom.code"
                label="Скопировать приглашение в игру"
                :to="{ name: 'games', query: { invite: currentRoom.code } }"
            /></span>
            <button
              v-if="!apiBase || currentRoom.status === 'waiting'"
              class="btn btn-ok _color-regular"
              type="button"
              @click="closeCurrentRoom"
            >
              {{ canEditRoom(currentRoom) ? 'Закрыть' : 'Выйти' }}
            </button>
          </div>
          <div class="VueGamesRooms-list your-game-list">
            <article
              v-for="room in [currentRoom]"
              :id="room.id"
              :key="room.id"
              :mnpl-room_id="room.id"
              class="VueGamesRoomsOne _game_mode_0"
              :data-mode="room.modeId"
              :class="`_game_submode_${room.submode}`"
            >
              <div class="VueGamesRoomsOne-body">
                <div class="VueGamesRoomsOne-body-head">
                  <div class="VueGamesRoomsOne-body-head-info">
                    <div class="_type">
                      <div>{{ room.title }}</div>
                    </div>
                    <div
                      v-if="room.settings?.timers && room.settings.turnSeconds"
                      title="Время хода"
                    >
                      <svg
                        width="16"
                        height="16"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        aria-hidden="true"
                      >
                        <circle cx="12" cy="12" r="9" />
                        <path d="M12 6v6l4 2" />
                      </svg>
                      <div>{{ room.settings.turnSeconds }} сек.</div>
                    </div>
                    <div v-for="flag in room.flags" :key="flag" :class="modifierClass(flag)">
                      <svg
                        class="icon"
                        :viewBox="
                          flag === 'jackpot'
                            ? '0 0 31.36 23.87'
                            : flag === 'park'
                              ? '0 0 160 160'
                              : flag === 'roulette'
                                ? '0 0 52 52'
                                : '0 0 100 100'
                        "
                        aria-hidden="true"
                      >
                        <use :href="`#game-modifier-${flag}`" />
                      </svg>
                      <div>
                        {{
                          {
                            jackpot: 'С джекпотом',
                            wormhole: 'С порталом',
                            park: 'С парком',
                            roulette: 'С рулеткой',
                            notimers: 'Без таймеров',
                          }[flag]
                        }}
                      </div>
                    </div>
                  </div>
                  <div class="VueGamesRoomsOne-body-head-actions">
                    <div
                      class="_destroy"
                      role="button"
                      tabindex="0"
                      aria-label="Закрыть игру"
                      @click="closeCurrentRoom"
                    ></div>
                  </div>
                </div>
                <GameRoomMembers
                  :players="currentSeats"
                  own
                  :busy="busy || savingRoom"
                  :editable="
                    !!apiBase &&
                    canEditRoom(room) &&
                    room.status === 'waiting' &&
                    room.modeId !== 'competitive'
                  "
                  @add-bot="changeBot($event)"
                  @remove-bot="changeBot($event, true)"
                />
              </div>

              <p v-if="room.status === 'started'" class="paragraph" role="status">
                Игра запущена ·
                <RouterLink :to="{ name: 'game', params: { roomId: room.id } }"
                  >Вернуться в игру</RouterLink
                >
              </p>
              <p v-else-if="!canEditRoom(room)" class="paragraph">
                Ожидаем запуска игры владельцем комнаты.
              </p>
              <div v-else class="VueGamesRoomsOne-settings your-game-settings">
                <div class="VueGamesRoomsOne-settings-one">
                  <div class="title title-5">Настройки комнаты</div>
                  <div class="form form-horizontal form-small">
                    <div class="form-row grid grid-of-2">
                      <label class="grid-7" for="your-game-private">Приватная комната</label>
                      <div class="grid-5">
                        <input
                          id="your-game-private"
                          v-model="roomForm.private"
                          type="checkbox"
                          class="_async switcher"
                        />
                        <div
                          class="switcher _async"
                          aria-hidden="true"
                          @click="roomForm.private = !roomForm.private"
                        ></div>
                      </div>
                    </div>
                    <div class="form-row grid grid-of-2">
                      <label class="grid-7" for="your-game-autostart">Автостарт игры</label>
                      <div class="grid-5">
                        <input
                          id="your-game-autostart"
                          v-model="roomForm.autostart"
                          type="checkbox"
                          class="_async switcher"
                        />
                        <div
                          class="switcher _async"
                          @click="roomForm.autostart = !roomForm.autostart"
                        ></div>
                      </div>
                    </div>
                    <div class="form-row grid grid-of-2">
                      <label class="grid-7">Количество игроков</label>
                      <div class="grid-5">
                        <span v-if="roomForm.teams">4 (2×2)</span>
                        <span v-else-if="room.submode === 5">{{ roomForm.players }}</span>
                        <div v-else class="stepper">
                          <button
                            class="stepper-btn"
                            type="button"
                            aria-label="Уменьшить число игроков"
                            :disabled="
                              roomForm.players <=
                              Math.max(2, currentSeats.filter((p) => !p.slot).length)
                            "
                            @click="roomForm.players -= 1"
                          ></button>
                          <div class="stepper-val">{{ roomForm.players }}</div>
                          <button
                            class="stepper-btn"
                            type="button"
                            aria-label="Увеличить число игроков"
                            :disabled="roomForm.players >= 5"
                            @click="roomForm.players += 1"
                          ></button>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
                <div class="VueGamesRoomsOne-settings-line"></div>
                <div class="VueGamesRoomsOne-settings-one">
                  <div class="title title-5">Настройки игры</div>
                  <div class="form form-horizontal form-small">
                    <div class="form-row grid grid-of-2">
                      <label class="grid-8">Таймеры</label>
                      <div class="grid-4">
                        <input v-model="roomForm.timers" type="checkbox" class="_async switcher" />
                        <div
                          class="switcher _async"
                          @click="roomForm.timers = !roomForm.timers"
                        ></div>
                      </div>
                    </div>
                    <div v-if="roomForm.timers" class="form-row grid grid-of-2">
                      <label for="room-timer-picker" class="grid-7">Время хода</label>
                      <div class="grid-5">
                        <RoomOptionPicker
                          id="room-timer-picker"
                          v-model="roomForm.turnSeconds"
                          label="Время хода"
                          :text="roomForm.turnSeconds + ' сек.'"
                          :options="turnSecondsOptions"
                        />
                      </div>
                    </div>
                    <div
                      v-if="roomForm.modeId !== 'retro' && currentRoom?.modeId !== 'retro'"
                      class="form-row grid grid-of-2"
                    >
                      <label for="room-corner-picker" class="grid-7">Угловое поле</label>
                      <div class="grid-5">
                        <RoomOptionPicker
                          id="room-corner-picker"
                          v-model="roomForm.corner"
                          :options="cornerOptions"
                          :text="['Парк', 'Рулетка', 'Джекпот', 'Портал'][roomForm.corner]"
                          label="Угловое поле"
                        >
                          <svg
                            fill="currentColor"
                            :viewBox="
                              roomForm.corner === 2
                                ? '0 0 31.36 23.87'
                                : roomForm.corner === 1
                                  ? '0 0 52 52'
                                  : roomForm.corner === 0
                                    ? '0 0 160 160'
                                    : '0 0 100 100'
                            "
                            aria-hidden="true"
                          >
                            <use :href="`#game-modifier-${roomIconByCorner[roomForm.corner]}`" />
                          </svg>
                        </RoomOptionPicker>
                      </div>
                    </div>
                  </div>
                  <div class="your-game-actions">
                    <button
                      class="btn btn-ok mode-launch"
                      type="button"
                      :disabled="busy || savingRoom"
                      @click="startCurrentRoom"
                    >
                      Запустить
                    </button>
                  </div>
                </div>
              </div>
            </article>
          </div>
          <div v-if="error" class="games-error">{{ error }}</div>
        </div>
      </div>
      <div class="VueGamesRooms-section _waiting-games">
        <div class="block block-notrimcontent">
          <div class="title title-3 waiting-title">
            <span>Ожидают игры</span>
            <RoomCodeJoin
              :invite="invite"
              v-if="apiBase && !currentRoom && !waitingForMatch"
              :busy="busy"
              :error="codeError"
              @clear="codeError = ''"
              @join="join(null, null, $event)"
            />
            <button
              class="btn btn-ok _color-regular create-room-button"
              id="create-room"
              type="button"
              :disabled="Boolean(currentRoom) || waitingForMatch"
              @click="openCreateRoom"
            >
              Создать игру
            </button>
          </div>
          <div class="VueGamesRooms-list">
            <article
              v-for="room in waitingRooms"
              :key="room.id"
              class="VueGamesRoomsOne _game_mode_0"
              :data-mode="room.modeId"
              :class="`_game_submode_${room.submode}`"
            >
              <div class="VueGamesRoomsOne-body">
                <div class="VueGamesRoomsOne-body-head">
                  <div class="VueGamesRoomsOne-body-head-info">
                    <div class="_type">
                      <span v-if="room.settings?.private" class="private-label">Приватная</span>
                      <div>{{ room.title }}</div>
                    </div>
                    <div
                      v-if="room.settings?.timers && room.settings.turnSeconds"
                      title="Время хода"
                    >
                      <svg
                        width="16"
                        height="16"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        aria-hidden="true"
                      >
                        <circle cx="12" cy="12" r="9" />
                        <path d="M12 6v6l4 2" />
                      </svg>
                      <div>{{ room.settings.turnSeconds }} сек.</div>
                    </div>
                    <div v-if="room.flags?.includes('jackpot')" class="_with_jackpot">
                      <svg class="icon" viewBox="0 0 31.36 23.87" aria-hidden="true">
                        <use href="#game-modifier-jackpot" />
                      </svg>
                      <div>С джекпотом</div>
                    </div>
                    <div v-if="room.flags?.includes('wormhole')" class="_with_wormhole">
                      <svg class="icon" viewBox="0 0 100 100" aria-hidden="true">
                        <use href="#game-modifier-wormhole" />
                      </svg>
                      <div>С порталом</div>
                    </div>
                    <div v-if="room.flags?.includes('park')" class="_with_park">
                      <svg class="icon" viewBox="0 0 160 160" aria-hidden="true">
                        <use href="#game-modifier-park" />
                      </svg>
                      <div>С парком</div>
                    </div>
                    <div v-if="room.flags?.includes('notimers')" class="_notimers">
                      <svg class="icon" viewBox="0 0 100 100" aria-hidden="true">
                        <use href="#game-modifier-notimers" />
                      </svg>
                      <div>Без таймеров</div>
                    </div>
                  </div>
                  <div class="VueGamesRoomsOne-body-head-actions">
                    <div
                      v-if="canEditRoom(room)"
                      class="_destroy"
                      role="button"
                      tabindex="0"
                      aria-label="Удалить игру"
                      @click="removeRoom(room)"
                      @keydown.enter="removeRoom(room)"
                    ></div>
                  </div>
                </div>
                <GameRoomMembers :players="room.players" @join="join(room, $event)" />
              </div>
            </article>
            <div v-if="!waitingRooms.length" class="emptylistmessage">Нет ожидающих игр.</div>
          </div>
        </div>
      </div>
      <section v-if="apiBase && auth.user && liveTables.length" class="block live-games">
        <h3 class="title title-3">
          Сейчас играют <span class="title-counter">{{ liveTables.length }}</span>
        </h3>
        <div v-for="t in liveTables" :key="t.roomId" class="live-row" :data-mode="t.modeId">
          <div>
            <strong>{{ t.players.join(' · ') }}</strong>
            <small
              ><b class="mode-name">{{ t.title || 'Обычная игра' }}</b> {{ t.teams ? '2×2' : '' }}
              <template v-if="t.round"
                >· Раунд {{ t.round }} · Зрители: {{ t.viewers }}</template
              ></small
            >
          </div>
          <RouterLink class="btn btn-ok" :to="{ name: 'game', params: { roomId: t.roomId } }">{{
            t.players.includes(auth.user.nick) ? 'Вернуться' : 'Смотреть'
          }}</RouterLink>
        </div>
      </section>
    </div>
  </div>
  <div
    v-if="dialogOpen"
    class="dialog-container games-dialog"
    role="dialog"
    aria-modal="true"
    @click.self="dialogOpen = false"
  >
    <div class="dialog-wrapper">
      <div class="GamesNewroom">
        <button class="dialog-close" type="button" aria-label="Закрыть" @click="dialogOpen = false">
          <svg viewBox="0 0 512 512">
            <line x1="368" y1="368" x2="144" y2="144" />
            <line x1="368" y1="144" x2="144" y2="368" />
          </svg>
        </button>
        <div class="GamesNewroom-modes">
          <button
            v-for="mode in gameModes"
            :key="mode.id"
            :data-mode="mode.id"
            type="button"
            class="GamesNewroom-modes-one"
            :class="[
              mode.gameMode,
              { _selected: selectedModeId === mode.id, _disabled: mode.locked },
            ]"
            @click="selectGameMode(mode.id)"
          >
            <div class="GamesNewroom-modes-one-title">{{ mode.title }}</div>
            <div class="GamesNewroom-modes-one-subtitle">{{ mode.subtitle }}</div>
          </button>
        </div>
        <div class="GamesNewroom-block" :class="selectedMode.gameMode" :data-mode="selectedMode.id">
          <div class="title GamesNewroom-block-title title-4">{{ selectedMode.title }}</div>
          <p>
            <template v-for="(part, index) in selectedMode.description" :key="index">
              <RouterLink v-if="part.href?.startsWith('/')" :to="part.href">
                {{ part.text }}
              </RouterLink>
              <a v-else-if="part.href" :href="part.href" target="_blank" rel="noopener noreferrer">
                {{ part.text }}
              </a>
              <template v-else
                >{{ part.text }}<br v-if="part.text?.includes('\n')" /><br
                  v-if="part.text?.includes('\n')"
              /></template>
            </template>
          </p>
          <template v-if="selectedMode.locked"
            ><div class="GamesNewroom-block-settings form form-horizontal form-small">
              <div class="form-row grid grid-of-2">
                <label class="grid-medium-7">В очереди · матч на 4</label>
                <div class="grid-medium-5">{{ competitiveQueueCount }}</div>
              </div>
            </div>
            <div class="GamesNewroom-block-buttons">
              <button
                type="button"
                class="button button-small"
                :disabled="busy"
                @click="startRoomSetup"
              >
                Войти в сбор
              </button>
            </div></template
          ><template v-else
            ><div class="GamesNewroom-block-settings form form-horizontal form-small">
              <div class="form-row grid grid-of-2">
                <label class="grid-medium-4">Игроки</label>
                <div class="grid-medium-8" style="display: flex; justify-content: flex-end">
                  <div class="GamesNewroomMaxplayers">
                    <span
                      class="GamesNewroomMaxplayers-indicator"
                      :style="{
                        '--indicator-index': roomForm.teams ? 4 : Number(roomForm.players) - 2,
                      }"
                      aria-hidden="true"
                    />
                    <div class="GamesNewroomMaxplayers-numbers">
                      <button
                        v-for="count in [2, 3, 4, 5]"
                        :key="count"
                        type="button"
                        :class="{
                          _selected: roomForm.players === count && !roomForm.teams,
                          _disabled: selectedMode.id === 'disposition',
                        }"
                        :disabled="selectedMode.id === 'disposition'"
                        @click="setPlayerCount(count)"
                      >
                        {{ count }}
                      </button>
                    </div>
                    <div
                      v-if="selectedMode.playerCounts.includes('2x2')"
                      class="GamesNewroomMaxplayers-teams"
                      :class="{ _selected: roomForm.teams }"
                    >
                      <button
                        type="button"
                        :class="{ _selected: roomForm.teams }"
                        @click="setPlayerCount('2x2')"
                      >
                        2x2
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            </div>
            <div class="GamesNewroom-block-settings form form-horizontal form-small">
              <div class="title title-5">Настройки комнаты</div>
              <div v-if="selectedMode.id === 'timed'" class="form-row grid grid-of-2">
                <label class="grid-medium-7">Время партии</label>
                <div class="grid-medium-5">
                  <RoomOptionPicker
                    v-model="roomForm.minutes"
                    label="Время партии"
                    :text="roomForm.minutes + ' мин.'"
                    :options="[15, 30, 45, 60, 90, 120, 150, 180]"
                  />
                </div>
              </div>
              <div v-if="roomForm.timers" class="form-row grid grid-of-2">
                <label for="create-timer-picker" class="grid-medium-7">Время хода</label>
                <div class="grid-medium-5">
                  <RoomOptionPicker
                    id="create-timer-picker"
                    v-model="roomForm.turnSeconds"
                    label="Время хода"
                    :text="roomForm.turnSeconds + ' сек.'"
                    :options="turnSecondsOptions"
                  />
                </div>
              </div>
              <div class="form-row grid grid-of-2">
                <label class="grid-medium-7">Приватная комната</label>
                <div class="grid-medium-5">
                  <input v-model="roomForm.private" type="checkbox" class="switcher" />
                  <div class="switcher" @click="roomForm.private = !roomForm.private"></div>
                </div>
              </div>
              <div class="form-row grid grid-of-2">
                <label class="grid-medium-7">Автостарт игры</label>
                <div class="grid-medium-5">
                  <input v-model="roomForm.autostart" type="checkbox" class="switcher" />
                  <div class="switcher" @click="roomForm.autostart = !roomForm.autostart"></div>
                </div>
              </div>
            </div>
            <div class="GamesNewroom-block-buttons">
              <button
                type="button"
                class="button button-small"
                :disabled="busy"
                @click="startRoomSetup"
              >
                Создать комнату
              </button>
            </div></template
          >
          <div v-if="error" class="games-error">{{ error }}</div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.waiting-title,
.game-name {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.waiting-title > span {
  margin-right: auto;
}
.waiting-title #create-room {
  position: static;
  margin: 0;
}
.room-code {
  user-select: all;
  cursor: text;
  border-radius: 5px;
  padding: 5px 8px 5px 11px;
  background: #3bafda18;
  color: #309ac6;
  font: 600 17px/1.2 monospace;
  letter-spacing: 3px;
}
@media (max-width: 1000px) {
  .waiting-title .code-join {
    order: 1;
    flex-basis: 100%;
  }
  .waiting-title span {
    font-size: 19px;
  }
}

.GamesNewroom-modes-one[data-mode='competitive']._selected._competitive,
.GamesNewroom-block[data-mode='competitive'] .GamesNewroom-block-buttons .button {
  background-image: var(--color-gamemode-competitive-gradient);
}
[data-mode='regular'] {
  --mode-color: #8cbb50;
}
[data-mode='timed'] {
  --mode-color: #419fd0;
}
[data-mode='competitive'] {
  --mode-color: #e99344;
}
[data-mode='speeddie'] {
  --mode-color: #df6372;
}
[data-mode='disposition'] {
  --mode-color: #36b29a;
}
[data-mode='rearrange-v3'] {
  --mode-color: #9274cf;
}
[data-mode='retro'] {
  --mode-color: var(--color-gamesubmode-retro);
}
.GamesNewroom-modes-one:not(._selected) {
  box-shadow: inset 3px 0 var(--mode-color, transparent);
}
.GamesNewroom-modes-one[data-mode]:not(._retro, ._roulette)._selected {
  background-color: var(--mode-color);
}
.VueGamesRoomsOne[data-mode='timed'] ._type::before {
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='white' stroke-width='2' stroke-linecap='round'%3E%3Ccircle cx='12' cy='12' r='8'/%3E%3Cpath d='M12 7v5l3 2'/%3E%3C/svg%3E");
}
.GamesNewroom-block .GamesNewroomMaxplayers-indicator,
.VueGamesRoomsOne[data-mode] .VueGamesRoomsOne-body-head-info > ._type::before {
  background-color: var(--mode-color);
}
.VueGamesRoomsOne[data-mode] .VueGamesRoomsOne-body-head-info > ._type > div,
.mode-name {
  color: var(--mode-color);
}
.GamesNewroom-block .GamesNewroom-block-buttons .button,
.VueGamesRoomsOne .mode-launch.btn {
  background: var(--mode-color, #8cbb50);
  color: white;
  transition: filter 0.18s ease;
}
.GamesNewroom-block-buttons .button:enabled:hover,
.mode-launch:enabled:hover {
  filter: brightness(1.07);
}
.leaders li,
.live-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 0;
  border-top: 1px solid var(--color-border-1);
}
.leaders {
  list-style: none;
  padding: 0;
}
.leaders span,
.live-row small {
  color: var(--color-font-2);
}
.leaders a {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.leaders strong,
.live-row a {
  margin-left: auto;
  white-space: nowrap;
}
.live-row {
  margin: 0 20px;
  overflow-wrap: anywhere;
}
.live-row small {
  display: block;
  margin-top: 3px;
}
.Gchat-create {
  display: flex;
  gap: 10px;
  margin: 0 20px 20px;
}
.Gchat-create input {
  flex: 1;
  min-width: 0;
}
.Gchat-login-note {
  margin: 0 20px 20px;
  color: var(--color-font-2);
}
.games-error {
  margin: 8px 20px;
  color: #da4553;
}
.games-dialog {
  position: fixed;
  inset: 0;
  z-index: 100000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  background: rgba(0, 0, 0, 0.55);
}
.games-dialog .dialog-wrapper {
  max-width: 100%;
  overflow: visible;
}
.games-dialog .GamesNewroom {
  position: relative;
  overflow: visible;
}
.games-dialog .GamesNewroom-modes {
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-width: none;
}
.games-dialog .GamesNewroom-modes::-webkit-scrollbar {
  display: none;
}
.games-dialog .GamesNewroom-block {
  left: 0;
  padding-top: 45px;
}
.games-dialog .GamesNewroom-block > .dialog-close {
  position: absolute;
  top: 8px;
  right: -42px;
  z-index: 3;
  border: 0;
  padding: 5px;
  width: 30px;
  height: 30px;
  background: transparent;
  color: var(--color-font-2);
  cursor: pointer;
}
.games-dialog .GamesNewroom-block > .dialog-close svg {
  width: 100%;
  height: 100%;
}
.games-dialog .GamesNewroom-block > .dialog-close line {
  fill: none;
  stroke: currentColor;
  stroke-linecap: round;
  stroke-linejoin: round;
  stroke-width: 32px;
}
.GamesNewroom-block-settings .title {
  margin: 10px 0;
}
.room-waiting-form-title {
  margin: 0 !important;
  border-bottom: 1px solid #e6e6e6;
  padding: 20px;
}
.room-waiting-card {
  margin: 0;
}
.room-waiting-form > .VueGamesRoomsOne-settings {
  border-top: 1px solid #e6e6e6;
}
.your-game-list {
  margin: 20px 0 0;
  padding-bottom: 20px;
}
.games-page .btn.btn-ok.create-room-button {
  --btn-var-color: #8cc152;
  --btn-var-color-easy: rgba(140, 193, 82, 0.25);
  --btn-var-color-medium: rgba(140, 193, 82, 0.33);
  --btn-var-color-hard: rgba(140, 193, 82, 0.85);
  --btn-var-font-color: #fff;
}
.your-game-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.private-label {
  margin-right: 8px;
  padding: 3px 7px;
  border-radius: 4px;
  background: #3bafda20;
  color: var(--color-font);
  font-size: 12px;
}
.your-game-actions {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
.your-game-divider {
  height: 1px;
  margin: 0 20px;
  background: #e6e6e6;
}
.your-game-settings {
  display: flex;
  flex-flow: row nowrap;
  align-items: stretch;
  margin: 0 20px;
  border-top: 1px solid #e6e6e6;
  padding: 20px 0;
}
.your-game-settings .VueGamesRoomsOne-settings-one {
  flex: 1 1 0;
  min-width: 0;
}
.your-game-settings .title.title-5 {
  margin-top: 0 !important;
  margin-left: 0 !important;
}
.your-game-settings .form-small {
  margin-right: 0 !important;
  margin-bottom: 0 !important;
  margin-left: 0 !important;
}
.your-game-settings .form-row > label {
  text-align: left;
}
.your-game-settings .form-row > div {
  display: flex;
  justify-content: flex-end;
}
.your-game-settings .VueGamesRoomsOne-settings-line {
  align-self: stretch;
  flex: 0 0 1px;
  margin: 0 20px;
  border-left: 1px solid #e6e6e6;
}
body[theme='dark'] .your-game-settings .VueGamesRoomsOne-settings-line {
  border-left-color: #3d3e46;
}
body[theme='dark'] .your-game-settings {
  border-top-color: #3d3e46;
}
.your-game-settings button.stepper-btn {
  border: 0;
  padding: 0;
}
.your-game-settings button.stepper-btn:disabled {
  opacity: 0.5;
}
body[theme='dark'] .room-waiting-form-title,
body[theme='dark'] .room-waiting-form > .VueGamesRoomsOne-settings {
  border-color: #3d3e46;
}
</style>

import { botIcon } from '@/botModels'
import { reactive, onUnmounted, markRaw } from 'vue'
import { apiBase, request } from '@/mocks/api'
import { corners } from '@/assets/board'
import defaultAvatar from '@/assets/images/default_avatar.png'

let database
function openCache() {
  if (!database)
    database = new Promise((resolve, reject) => {
      const db = indexedDB.open('monopoly-tables', 1)
      db.onupgradeneeded = () => db.result.createObjectStore('snapshots')
      db.onerror = () => reject(db.error)
      db.onsuccess = () => resolve(db.result)
    })
  return database
}
export async function cached(key) {
  const db = await openCache()
  return new Promise((resolve, reject) => {
    const req = db.transaction('snapshots').objectStore('snapshots').get(key)
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}
async function remember(key, state) {
  const db = await openCache()
  return new Promise((resolve, reject) => {
    const tx = db.transaction('snapshots', 'readwrite')
    tx.oncomplete = resolve
    tx.onabort = () => reject(tx.error)
    const store = tx.objectStore('snapshots')
    const req = store.get(key)
    req.onsuccess = () => {
      if (!req.result || req.result.version < state.version) store.put(state, key)
    }
  })
}
export function onlineTable(initial, key, replay = false) {
  const path = '/tables/' + initial.roomId
  const game = reactive({
    players: [],
    fields: [],
    version: 0,
    offline: !replay,
    seconds: 0,
    deal: null,
    busy: false,
    error: '',
  })
  const self = initial.self
  const me = initial.accountId ?? initial.players[self].userId
  const watchQuery = self === -1 ? '?watch=1' : ''
  function matchesAccount(s) {
    return s.self === self && (s.accountId || s.players[s.self]?.userId) === me
  }
  let clock = 0,
    lastSeen = Date.now(),
    stream,
    closed = false,
    retry
  function apply(s) {
    if (closed || (!replay && (s.version < game.version || !matchesAccount(s)))) return
    const { players, fields, deal, auction, messages, viewers, ...rest } = s
    if (viewers) game.viewers = viewers
    clock = Date.parse(s.serverTime) - Date.now()
    if (game.version === s.version) return
    if (!replay) remember(key, s).catch((e) => console.warn('Снимок не сохранён', e))
    for (const [i, p] of players.entries()) {
      game.players[i] ??= {}
      Object.assign(game.players[i], p, {
        avatar: p.botModel ? botIcon(p.botModel) : p.avatar || defaultAvatar,
        self: i === self,
      })
    }
    for (const [i, f] of fields.entries()) {
      game.fields[i] ??= {}
      const corner = i === 20 ? corners.find((c) => c.name === f.name) : null
      Object.assign(game.fields[i], corner, f)
    }
    if (replay) {
      game.ended = null
      game.winningTeams = undefined
    }
    Object.assign(game, rest)
    if (s.phase === 'moving') game.moveStart = s.players[s.turn].position
    game.auction = auction && { ...auction, field: game.fields[auction.fieldIndex] }
    game.offer = deal
    if (
      game.phase !== 'roll' ||
      game.turn !== self ||
      game.deal?.parties.some((i) => game.players[i].status !== 'active')
    )
      game.deal = null
    game.messages = replay
      ? markRaw(messages)
      : messages.map((m) => ({
          ...m,
          channel:
            m.channel === 'private'
              ? 'p' + (m.player === self ? m.recipient : m.player)
              : m.channel,
          text: m.text,
        }))
    tick()
  }
  function connect() {
    if (closed) return
    stream = new EventSource(apiBase + path + '/events' + watchQuery, { withCredentials: true })
    if (self === -1)
      stream.addEventListener('analysis', (event) => {
        const { version, forecast } = JSON.parse(event.data)
        if (version === game.version) game.forecast = forecast
      })
    stream.addEventListener('state', (event) => {
      const s = JSON.parse(event.data)
      if (!matchesAccount(s)) {
        stream.close()
        game.offline = true
        return
      }
      lastSeen = Date.now()
      game.offline = false
      apply(s)
    })
    stream.addEventListener('heartbeat', (event) => {
      lastSeen = Date.now()
      game.viewers = JSON.parse(event.data).viewers ?? []
    })
    stream.onerror = reconnect
  }
  function reconnect() {
    if (closed || retry) return
    stream.close()
    game.offline = true
    retry = setTimeout(() => {
      retry = null
      connect()
    }, 1800)
  }
  function tick(replayOffset = 0) {
    if (!replay && !game.offline && Date.now() - lastSeen > 11000) reconnect()
    if (game.offline) return
    const now = replay ? Date.parse(game.serverTime) + replayOffset : Date.now() + clock
    if (game.phase !== 'finished')
      game.elapsed = Math.max(0, Math.floor((now - Date.parse(game.started)) / 1000))
    game.seconds = game.deadline ? Math.max(0, (Date.parse(game.deadline) - now) / 1000) : 0
    if (!replay && game.phase === 'moving') {
      const player = game.players[game.turn]
      const steps = Math.abs(game.travel || game.dice.reduce((sum, n) => sum + n, 0))
      const progress = Math.max(0, steps - Math.ceil(game.seconds * 8))
      player.position = (game.moveStart + (game.travel < 0 ? -progress : progress) + 40) % 40
    }
  }
  function log(text) {
    game.error = text
  }
  async function dispatch(action) {
    if (replay || game.offline || game.busy || self === -1) return
    game.busy = true
    game.error = ''
    try {
      const state = await request(path + '/commands', {
        expectedVersion: game.version,
        commandId: crypto.randomUUID(),
        action,
      })
      apply(state)
      if (action.type === 'propose') game.deal = null
    } catch (e) {
      log(e.message)
      if (game.deal) game.deal.error = e.message
      if (!e.status || e.status === 409) reconnect()
    } finally {
      game.busy = false
    }
  }
  function actions(f) {
    const labels = {
      build: f.level === 4 ? 'Отель' : 'Дом',
      sell: f.level === 5 ? 'Продать отель' : 'Продать дом',
      mortgage: 'Заложить',
      redeem: 'Выкупить',
    }
    const costs = {
      build: f.buildCost,
      sell: -f.buildCost,
      mortgage: -f.mortgageValue,
      redeem: f.redeemCost,
    }
    return (game.fieldActions.find((a) => a.fieldIndex === f.index)?.actions || []).map((type) => ({
      type,
      label: labels[type],
      cost: costs[type],
    }))
  }
  function contract(to) {
    if (game.allowedActions.includes('propose') && game.players[to].status === 'active')
      game.deal = { parties: [self, to], cash: [0, 0], selected: [], future: false, error: '' }
  }
  function tradable(f) {
    return (
      game.deal &&
      game.deal.parties.includes(f.owner) &&
      (game.modeId !== 'retro' || !f.mortgaged) &&
      !f.level &&
      (game.modeId === 'rearrange-v3' || !game.fields.some((x) => x.group === f.group && x.level))
    )
  }
  function toggleField(f) {
    if (!tradable(f)) {
      game.deal.error = 'Выберите имущество без построек. В Ретро нельзя передавать залог.'
      return
    }
    game.deal.error = ''
    const items = game.deal.selected
    if (items.includes(f.index)) items.splice(items.indexOf(f.index), 1)
    else items.push(f.index)
  }
  function side(i) {
    const d = game.deal
    return {
      cash: d.cash[i],
      fields: d.selected.filter((k) => game.fields[k].owner === d.parties[i]),
    }
  }
  function total(i) {
    return side(i).fields.reduce(
      (s, k) =>
        s + (game.fields[k].mortgaged ? game.fields[k].mortgageValue : game.fields[k].price),
      side(i).cash,
    )
  }
  function propose() {
    const x = total(0),
      y = total(1)
    if (!x || !y || Math.min(x, y) * 2 < Math.max(x, y)) {
      game.deal.error = 'Меньшая сумма должна быть не ниже половины большей.'
      return
    }
    return dispatch({ type: 'propose', to: game.deal.parties[1], give: side(0), receive: side(1) })
  }
  async function send(text, channel) {
    if (replay || game.offline) return false
    try {
      const target = channel.startsWith('p')
        ? { channel: 'private', recipient: Number(channel.slice(1)) }
        : { channel }
      await request(path + '/messages' + watchQuery, { text, ...target })
      return true
    } catch (e) {
      log(e.message)
      return false
    }
  }
  function disconnected() {
    reconnect()
  }
  if (!replay) window.addEventListener('offline', disconnected)
  apply(initial)
  if (!replay) connect()
  onUnmounted(() => {
    window.removeEventListener('offline', disconnected)
    closed = true
    stream?.close()
    clearTimeout(retry)
  })
  return {
    game,
    apply,
    tick,
    send,
    dispatch,
    actions,
    contract,
    tradable,
    toggleField,
    total,
    propose,
    log,
    rent: (f) => f.labelValue,
    manage: (f, label) =>
      dispatch({ type: actions(f).find((a) => a.label === label)?.type, fieldIndex: f.index }),
    roll: () => dispatch({ type: 'roll' }),
    release: () => dispatch({ type: 'release' }),
    auction: () => dispatch({ type: 'auction' }),
    bid: (accept) => dispatch({ type: accept ? 'bid' : 'pass' }),
    payRent: () => dispatch({ type: game.phase === 'debt' ? 'payDebt' : 'payRent' }),
    buy: () => dispatch({ type: 'buy' }),
    dismiss: () => {
      if (game.turn === self) dispatch({ type: 'dismissChance' })
    },
  }
}

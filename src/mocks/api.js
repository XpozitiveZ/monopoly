import { roomSeats } from './roomSeats'
import { defaultTurnSeconds, turnSecondsOptions } from '../assets/turnTimer.js'

// Мок-сервер: имитирует задержку и ответы бэкенда Monopoly One без сети.
const delay = (ms = 250) => new Promise((resolve) => setTimeout(resolve, ms))
const STORAGE_KEY = import.meta.env.VITE_API_BASE ? 'mnpl-server-lobby' : 'mnpl-mock-db'

const seedUsers = [
  { id: 6268939, nick: 'Mar5hM4llow', email: 'demo@example.com', password: 'demo1234', matches: 10, wins: 6 },
]
const seedGames = [
  { id: 'room-1', submode: 2, title: 'Быстрая игра', flags: ['wormhole'], players: [{ nick: 'Alexander', online: false }, { slot: 'join' }, { slot: 'vs' }, { nick: 'mashulikk', online: true }, { nick: 'Artur', online: true }] },
  { id: 'room-2', submode: 3, title: 'Русская рулетка', players: [{ nick: 'Виктор', online: true }, { nick: 'z0oLotk0', online: false }, { slot: 'join' }, { slot: 'join' }] },
  { id: 'room-3', submode: 4, title: 'Ретро', flags: ['notimers', 'park'], players: [{ nick: 'Павел', online: true }, { nick: '❤', online: true }, { slot: 'join' }, { slot: 'join' }] },
  { id: 'room-4', modeId: 'rearrange-v3', submode: 2, title: 'Перестановка', flags: ['jackpot'], players: [{ nick: 'ЛёхаКислый', online: true }, { nick: 'Marmozetka', online: true }, { nick: 'Yuki Tsunoda', online: true }, { slot: 'join' }, { slot: 'join' }] },
]
const seedChatMessages = [
  { id: 'msg-1', time: '17:04', nick: 'KEELOVI', text: 'когда 2к уже' },
  { id: 'msg-2', time: '17:04', nick: 'BENZ', text: 'Не не не' },
  { id: 'msg-3', time: '17:04', nick: 'ꜱᴇᴄʀᴇᴛ', text: 'что было однажды, то будет и дважды)' },
  { id: 'msg-4', time: '17:05', nick: 'Mikhail', text: 'соревы гоу' },
  { id: 'msg-5', time: '17:05', nick: 'Евгений', text: 'Нет' },
]
const seedFriends = [
  { nick: 'F1SHKA', online: true },
  { nick: 'Abs0lute', online: false },
]

function load() {
  try {
    const raw = JSON.parse(localStorage.getItem(STORAGE_KEY))
    if (raw) return raw
  } catch { /* ignore */ }
  return { users: seedUsers, session: null, friends: seedFriends, rooms: seedGames, chatMessages: seedChatMessages }
}
export const apiBase = import.meta.env.VITE_API_BASE?.replace(/\/$/, '')
const db = load()

export async function request(path, data, method = data ? 'POST' : 'GET') {
  const response = await fetch(apiBase + path, {
    credentials: 'include', method,
    ...(data ? {headers:{'Content-Type':'application/json'}, body:JSON.stringify(data)} : {}),
  })
  if(response.status === 204) return null
  const body = await response.json().catch(()=>({message:'Нет связи с сервером.'}))
  if(!response.ok) throw Object.assign(new Error(body.message || 'Ошибка сервера'), {status: response.status})
  return body
}

// Only remember the identity used to locate a read-only offline game snapshot.
export function offlineUser() {
  try {return JSON.parse(localStorage.getItem('table-user:'+apiBase))} catch {return null}
}
function identify(user) {
  const key='table-user:'+apiBase
  try {
    if(user)localStorage.setItem(key,JSON.stringify({id:user.id,nick:user.nick}))
    else localStorage.removeItem(key)
  } catch { /* online use still works without storage */ }
  db.session = user?.id ?? null
  db.users = user ? [{id:user.id, nick:user.nick, avatar:user.avatar}] : []
  return user
}

export function resetPassword(data) {
  return request('/auth/reset',data)
}
const save = () => {
  try { localStorage.setItem(STORAGE_KEY, JSON.stringify(db)) } catch { /* ignore */ }
}
const publicUser = ({ password: _password, ...user }) => user
const fail = (message) => Promise.reject(Object.assign(new Error(message), { code: message }))

export async function getSession() {
  if (apiBase) return identify(await request('/auth/session'))
  await delay(150)
  const user = db.users.find((u) => u.id === db.session)
  return user ? publicUser(user) : null
}

export async function login({ email, password }) {
  if (apiBase) return identify(await request('/auth/login', {email,password}))
  await delay()
  const user = db.users.find((u) => u.email.toLowerCase() === String(email).trim().toLowerCase())
  if (!user || user.password !== password) {
    if (Array.from(password).length < 4) return fail('Пароль слишком короткий. Минимальная длина — 4 символа.')
    return fail('Неверная почта или пароль.')
  }
  db.session = user.id
  save()
  return publicUser(user)
}

export async function register({ email, password, passwordRetype, nick, accepted }) {
  if (apiBase) return identify(await request('/auth/register', { email,password,passwordRetype,nick,accepted }))
  await delay()
  email = String(email).trim()
  nick = String(nick).trim()
  if (!email || !password || !nick) return fail('Заполните все поля.')
  if (Array.from(password).length < 4 || Array.from(password).length > 32) return fail('Пароль должен содержать от 4 до 32 символов.')
  if (nick.length < 2 || nick.length > 20) return fail('Ник должен содержать от 2 до 20 символов.')
  if (password !== passwordRetype) return fail('Пароли не совпадают.')
  if (!accepted) return fail('Необходимо принять Правила Сайта.')
  if (db.users.some((u) => u.email.toLowerCase() === email.toLowerCase())) return fail('Эта почта уже зарегистрирована.')
  if (db.users.some((u) => u.nick.toLowerCase() === nick.toLowerCase())) return fail('Этот никнейм занят.')
  const user = { id: Date.now() % 10000000, nick, email, password, matches: 0, wins: 0 }
  db.users.push(user)
  db.session = user.id
  save()
  return publicUser(user)
}

export async function restorePassword({ email }) {
  if (apiBase) return request('/auth/restore',{email})
  await delay()
  if (!email) return fail('Введите электронную почту.')
  return { sent: true }
}

export async function logout() {
  if (apiBase) return identify(await request('/auth/logout',{}))
  await delay(100)
  db.session = null
  save()
}

export async function getGames() {
  await delay()
  return seedGames
}

export function getLocalRoom(id) {
  return db.rooms?.find((room) => room.id === id)
}

export async function getGamesFeed() {
  if(apiBase)return request('/rooms')
  await delay()
  const rooms = (db.rooms || seedGames).map((room) => {
    if (!room.settings) return room
    if (room.status) return { ...room, settings: normalizeRoomSettings(room.settings) }
    // Older drafts stored provisional flags and did not insert the team divider.
    const settings = normalizeRoomSettings(room.settings)
    return { ...room, settings, status: 'waiting', flags: [], players: roomSeats(room.players, settings) }
  })
  return { rooms }
}

export async function getChatMessages() {
  if(apiBase)return request('/lobby/messages')
  await delay()
  return { messages: db.chatMessages || seedChatMessages, online: 1302 }
}

function normalizeRoomSettings(settings) {
  return {
    private: false,
    autostart: false,
    timers: true,
    ...settings,
    turnSeconds: turnSecondsOptions.includes(settings.turnSeconds) ? settings.turnSeconds : defaultTurnSeconds,
    players: settings.teams ? 4 : Math.min(5, Math.max(2, Math.trunc(Number(settings.players)) || 4)),
    corner: Math.min(3, Math.max(0, Math.trunc(Number(settings.corner)) || 0)),
  }
}

export async function createGameRoom({ modeId, submode, mode = 0, title, settings = {} }) {
  if(apiBase)return request('/rooms',{modeId,submode,mode,title,settings})
  const ownerId = db.session
  await delay(180)
  const user = db.users.find((entry) => entry.id === ownerId)
  if (!user || ownerId !== db.session) throw new Error('Войдите, чтобы создать комнату.')
  const normalizedSettings = normalizeRoomSettings(settings)
  const room = {
    id: `room-${Date.now()}`,
    mode,
    modeId,
    submode,
    title,
    ownerId,
    status: 'waiting',
    settings: normalizedSettings,
    flags: [],
    players: roomSeats([{ nick: user.nick, avatar: user.avatar, online: true }], normalizedSettings),
  }
  db.rooms = [room, ...(db.rooms || seedGames)]
  save()
  return room
}

export function startGameRoom(roomId, settings) {
  if(apiBase)return request('/rooms/'+roomId+'/start',settings)
  const room = db.rooms?.find((entry) => entry.id === roomId)
  if (db.session == null || !room || room.ownerId !== db.session || room.status === 'started') {
    throw new Error('Не удалось запустить комнату.')
  }
  const confirmedSettings = normalizeRoomSettings(settings)
  const corner = ['park', 'roulette', 'jackpot', 'wormhole'][confirmedSettings.corner]
  Object.assign(room, {
    status: 'started',
    settings: confirmedSettings,
    flags: confirmedSettings.timers ? [corner] : [corner, 'notimers'],
    players: roomSeats(room.players, confirmedSettings),
  })
  save()
  return room
}

export function closeGameRoom(roomId) {
  if(apiBase)return request('/rooms/'+roomId,null,'DELETE')
  if (db.session == null) return
  db.rooms = (db.rooms || seedGames).filter(
    (room) => room.id !== roomId || room.ownerId !== db.session,
  )
  save()
}

export async function sendChatMessage(text) {
  if(apiBase)return request('/lobby/messages',{text})
  await delay(100)
  const clean = String(text || '').trim().slice(0, 500)
  if (!clean) throw new Error('Введите сообщение.')
  const user = db.users.find((entry) => entry.id === db.session) || seedUsers[0]
  const message = { id: `msg-${Date.now()}`, time: new Date().toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' }), nick: user.nick, text: clean }
  db.chatMessages = [...(db.chatMessages || seedChatMessages), message].slice(-100)
  save()
  return message
}

function friendsFor(userId) {
  return db.friendsByUser?.[userId] ?? (userId === seedUsers[0].id ? db.friends ?? seedFriends : [])
}

export function respondToRequest(nick, direction, accept = false) {
  const path = '/friends/' + encodeURIComponent(nick) + '?request=' + direction
  return accept ? request(path, {}) : request(path, null, 'DELETE')
}

export async function removeFriend(nick) {
  if (apiBase) return request('/friends/' + encodeURIComponent(nick), null, 'DELETE')
  const userId = db.session
  await delay(150)
  if (userId == null) return fail('Войдите, чтобы изменить список друзей.')
  db.friendsByUser ??= {}
  db.friendsByUser[userId] = friendsFor(userId).filter((friend) => friend.nick !== nick)
  save()
}

export async function getProfile(nick) {
  if (apiBase) {
    try { return await request('/profiles/' + encodeURIComponent(nick)) }
    catch (error) { if (error.status !== 404) throw error }
  }
  await delay()
  const matchesNick = (entry) => entry.nick?.toLowerCase() === String(nick).toLowerCase()
  const user = db.users.find(matchesNick)
  if (user) {
    return {
      id: user.id,
      nick: user.nick,
      avatar: user.avatar,
      online: user.id === db.session,
      matches: user.matches ?? 0,
      wins: user.wins ?? 0,
      friends: friendsFor(user.id),
    }
  }

  const player = [
    { nick: 'VoidStrider', online: true },
    ...seedFriends,
    ...(db.rooms ?? seedGames).flatMap((room) => room.players),
    ...(db.chatMessages ?? seedChatMessages),
  ].find(matchesNick)
  return player
    ? { nick: player.nick, avatar: player.avatar, online: player.online, matches: 0, wins: 0, friends: [] }
    : null
}

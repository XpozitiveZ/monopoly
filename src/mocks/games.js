import { ref } from 'vue'
import { getGamesFeed, getChatMessages, createGameRoom, sendChatMessage } from './api'

export const gameModes = [
  {
    id: 'timed',
    submode: 6,
    title: 'На время',
    gameMode: '_timed',
    subtitle: 'Побеждает самый богатый игрок или команда.',
    description: [
      {
        text: 'Когда время истечёт, победит игрок или команда с наибольшим капиталом. Долги учитываются.',
      },
    ],
    playerCounts: [2, 3, 4, 5, '2x2'],
    roomSettings: true,
  },
  {
    id: 'competitive',
    submode: 1,
    title: 'Соревновательный',
    subtitle: 'Матч на четверых со случайными соперниками.',
    gameMode: '_competitive',
    description: [
      {
        text: 'В этом режиме вы играете на свой ранг со случайными соперниками. При победе ваш ранг повысится, при поражении — понизится.',
      },
    ],
    locked: true,
  },
  {
    id: 'regular',
    submode: 0,
    title: 'Обычная игра',
    subtitle: 'Классические правила игры.',
    gameMode: '_regular',
    description: [{ text: 'Классические правила игры.' }],
    playerCounts: [2, 3, 4, 5, '2x2'],
    roomSettings: true,
  },
  {
    id: 'speeddie',
    submode: 2,
    title: 'Быстрая игра',
    subtitle: 'Третий кубик и дополнительные правила, ускоряющие матч.',
    gameMode: '_speeddie',
    description: [
      {
        text: 'Тут действуют особые правила, ускоряющие классические матчи, например, невероятный третий кубик с бонусами и триплами, а также сокращённые таймеры.\n\n',
      },
      {
        text: 'Если вам интересно разобраться в правилах быстрой игры, прочитайте ',
      },
      { text: 'пост в нашем блоге', href: 'https://monopoly-one.com/blog/speeddie-tutorial' },
      { text: '.' },
    ],
    iconClass: '_with_wormhole',
    playerCounts: [2, 3, 4, 5, '2x2'],
    roomSettings: true,
  },
  {
    id: 'disposition',
    submode: 5,
    title: 'Расклад',
    subtitle: 'Быстрая игра, в которой все поля уже раскуплены.',
    gameMode: '_disposition',
    description: [
      {
        text: 'Быстрая игра на троих, но все поля уже имеют владельцев. Используйте доставшиеся поля, чтобы победить!\n\n',
      },
      {
        text: 'А ещё можно продавать на торгах заложенные поля, строить филиалы без ограничений и громко чихать, чтобы их снести. В общем, просто прочитайте ',
      },
      { text: 'правила вот тут', href: 'https://monopoly-one.com/blog/rasklad#rules' },
      { text: '.' },
    ],
    playerCounts: [3],
    fixedPlayers: true,
    roomSettings: true,
  },
  {
    id: 'rearrange-v3',
    submode: 2,
    title: 'Перестановка',
    subtitle: 'Поля перемешаны, строить можно сразу, без монополии.',
    gameMode: '_rearrange-v3',
    description: [
      {
        text: 'Режим из Шоу-матча M1 Cup Осень 2025: все поля переставляются случайным образом в начале игры, а строить филиалы можно, даже не владея всей монополией.',
      },
    ],
    jackpot: true,
    playerCounts: [2, 3, 4, 5],
    roomSettings: true,
  },
  {
    id: 'retro',
    submode: 4,
    title: 'Ретро',
    subtitle: 'Играйте на поле и по правилам из лета 2015.',
    gameMode: '_retro',
    description: [
      {
        text: 'Запускаем ностальгию! Играйте на поле и по правилам, которые действовали летом 2015.\n',
      },
      { text: 'Подробнее о правилах этого режима можно прочитать ' },
      { text: 'здесь', href: 'https://monopoly-one.com/blog/retro-update#rules' },
      { text: '.' },
    ],
    iconClass: '_with_park',
    playerCounts: [2, 3, 4, 5],
    roomSettings: true,
  },
  {
    id: 'roulette',
    submode: 3,
    title: 'Русская рулетка',
    subtitle: 'Катайтесь по полям и стреляйте. Ничего более.',
    gameMode: '_roulette',
    description: [
      {
        text: 'Тут нет полей, тут нечего покупать и продавать. Но всегда можно (и нужно!) играть в рулетку!',
      },
    ],
    iconClass: '_with_roulette',
    playerCounts: [2, 3, 4, 5],
    roomSettings: true,
  },
]

export const rooms = ref([])
export const chatMessages = ref([])
export const chatOnline = ref(1302)

export async function loadGamesPage() {
  const [gameData, chatData] = await Promise.all([getGamesFeed(), getChatMessages()])
  rooms.value = gameData.rooms
  chatMessages.value = chatData.messages
  chatOnline.value = chatData.online
}

export async function createRoom(modeId, settings) {
  const mode = gameModes.find((entry) => entry.id === modeId)
  if (!mode || mode.locked) throw new Error('Этот режим пока недоступен.')
  const room = await createGameRoom({ modeId, submode: mode.submode, title: mode.title, settings })
  rooms.value = [room, ...rooms.value]
  return room
}

export async function postChatMessage(text) {
  const message = await sendChatMessage(text)
  chatMessages.value = [...chatMessages.value, message]
}

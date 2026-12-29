import { reactive } from 'vue'
import { defaultTurnSeconds } from '../assets/turnTimer.js'

export const money = (n) => n.toLocaleString('en-US')
export const buildCost = (field) => Math.ceil(field.group / 2) * 500
const die = () => Math.floor(Math.random() * 6) + 1
const events = [
  ['Банк выплатил вам дивиденды', 500],
  ['Ремонт офиса', -300],
  ['Вы выиграли конкурс стартапов', 1000],
  ['Оплатите страховку', -150],
  ['Отправляйтесь на старт', 2000, 0],
]

// Timed transitions share one clock so manual clicks and timeouts cannot resolve a turn twice.
export function createTable(seats, board, timers = true, turnSeconds = defaultTurnSeconds) {
  const self = seats.findIndex((p) => p.self)
  const game = reactive({
    players: seats.map((p) => ({ ...p, balance: 15000, position: 0, jail: 0, score: 0 })),
    fields: board.map((f, index) => ({ ...f, index, owner: null, level: 0, mortgaged: false })),
    self,
    turn: self,
    round: 1,
    elapsed: 0,
    phase: 'roll',
    seconds: turnSeconds,
    dice: [],
    messages: [],
    chance: null,
    payment: null,
    deal: null,
    auction: null,
    jackpot: 0,
  })
  const { players, fields } = game
  const start = Date.now()
  let deadline = start + turnSeconds * 1000
  let next = Infinity
  let steps = 0
  let turns = 0
  let doubles = 0
  let extra = false
  const built = reactive(new Set())
  const current = () => players[game.turn]
  const group = (f) => fields.filter((other) => other.group === f.group)
  const complete = (f) =>
    f.owner != null && group(f).every((other) => other.owner === f.owner && !other.mortgaged)
  function log(text, player = game.turn, channel = 'all', recipients = null) {
    game.messages.push({ text, player, channel, chat: !!recipients, recipients })
    if (game.messages.length > 150) game.messages.shift()
  }
  function send(text, channel) {
    const recipients = players
      .map((_, id) => id)
      .filter(
        (id) =>
          id === self ||
          channel === 'all' ||
          channel === 'p' + id ||
          (channel === 'team' && Math.floor(id / 2) === Math.floor(self / 2)),
      )
    log(text, self, channel, recipients)
  }
  function phase(name, delay = Infinity) {
    if (['roll', 'buy', 'rent', 'debt'].includes(name)) {
      game.seconds = turnSeconds
      deadline = Date.now() + turnSeconds * 1000
    }
    game.phase = name
    next = delay === Infinity ? Infinity : Date.now() + delay
  }
  function begin() {
    built.clear()
    phase('roll', game.turn === self ? Infinity : 1700)
    if (game.turn !== self && current().balance > 3000) {
      const field = fields.find((f) => actions(f, game.turn).some((a) => a.level === 1))
      if (field) manage(field, actions(field, game.turn)[0].label, game.turn)
    }
  }
  function finish() {
    game.deal = null
    game.auction = null
    if (!extra) {
      doubles = 0
      game.turn = (game.turn + 1) % players.length
      game.round = 1 + Math.floor(++turns / players.length)
    } else log('ходит ещё раз за дубль')
    extra = false
    begin()
  }
  function rent(f) {
    if (f.owner == null) return f.price
    if (f.mortgaged) return 0
    const count = group(f).filter((other) => other.owner === f.owner && !other.mortgaged).length
    if (f.fleetRent || f.multipliers) return (f.fleetRent ?? f.multipliers)[count - 1]
    return f.rent[f.level] * (!f.level && complete(f) ? 2 : 1)
  }
  function actions(f, owner = self) {
    if (
      f.owner !== owner ||
      game.turn !== owner ||
      !(
        game.phase === 'roll' ||
        (['rent', 'debt'].includes(game.phase) && players[owner].balance < game.payment.fee)
      ) ||
      game.deal
    )
      return []
    const result = []
    const balance = players[owner].balance
    const cost = buildCost(f)
    if (
      game.phase === 'roll' &&
      f.rent &&
      complete(f) &&
      !built.has(f.group) &&
      f.level < 5 &&
      balance >= cost
    )
      result.push({ label: f.level === 4 ? 'Отель' : 'Дом', cost, level: 1 })
    if (f.level)
      result.push({
        label: f.level === 5 ? 'Продать отель' : 'Продать дом',
        cost: -cost / 2,
        level: -1,
      })
    if (f.mortgaged) {
      const price = Math.round(f.price * 0.55)
      if (game.phase === 'roll' && balance >= price) result.push({ label: 'Выкупить', cost: price })
    } else if (!group(f).some((other) => other.level))
      result.push({ label: 'Заложить', cost: -f.price / 2 })
    return result
  }
  function manage(f, label, owner = self) {
    const action = actions(f, owner).find((a) => a.label === label)
    if (!action) return
    players[owner].balance -= action.cost
    if (action.level === 1) built.add(f.group)
    if (action.level) f.level += action.level
    else f.mortgaged = !f.mortgaged
    log(
      action.label +
        ' · ' +
        f.name +
        ' · ' +
        (action.cost < 0 ? '+' : '−') +
        money(Math.abs(action.cost)) +
        'k',
      owner,
    )
  }
  function roll() {
    if (game.phase !== 'roll' || game.deal) return
    game.dice = [die(), die()]
    phase('dice', 1150)
  }
  function prison() {
    current().position = 10
    current().jail = 3
    extra = false
    log('отправляется в тюрьму')
  }
  function release() {
    if (game.phase !== 'roll' || !current().jail || current().balance < 500) return
    current().jail = 0
    current().balance -= 500
    log('платит 500k и выходит из тюрьмы')
  }
  function move() {
    const [a, b] = game.dice
    log('выбрасывает ' + a + ':' + b)
    const p = current()
    if (p.jail) {
      if (a !== b && --p.jail) {
        log('остаётся в тюрьме')
        return finish()
      }
      p.jail = 0
      if (a !== b) {
        steps = a + b
        return chargeBank(500, 'Выход из тюрьмы', 'jail')
      }
      log('выходит из тюрьмы')
    } else if (a === b) {
      if (++doubles === 3) {
        prison()
        return finish()
      }
      extra = true
    }
    steps = a + b
    phase('moving', 100)
  }
  function step() {
    const p = current()
    p.position = (p.position + 1) % fields.length
    if (!p.position) {
      p.balance += 2000
      log('проходит старт и получает 2,000k')
    }
    phase(--steps ? 'moving' : 'land', 125)
  }
  function land() {
    const p = current()
    const i = p.position
    const f = fields[i]
    if (f.price && f.owner == null) {
      log('попадает на ' + f.name + ' и задумывается о покупке')
      return phase('buy', game.turn === self ? Infinity : 1300)
    }
    if (f.name === 'Шанс') {
      const [text, amount, destination] = events[Math.floor(Math.random() * events.length)]
      game.chance = { text, amount, destination, effect: 'cash' }
      log(text + ' · ' + (amount > 0 ? '+' : '') + money(amount) + 'k')
      return phase('chance', 5000)
    }
    if (f.price && f.owner !== game.turn && !f.mortgaged) {
      const fee = rent(f) * (f.multipliers ? game.dice[0] + game.dice[1] : 1)
      game.payment = { fee, owner: f.owner, name: f.name }
      log('попадает на ' + f.name + ' · аренда ' + money(fee) + 'k')
      return phase('rent', game.turn === self ? Infinity : 1300)
    } else if (i === 30) prison()
    else if (f.tax) {
      return chargeBank(f.tax, f.name, 'tax')
    } else if (i === 0) {
      p.balance += 1000
      log('получает ещё 1,000k за остановку на старте')
    } else if (f.name === 'Джекпот') {
      p.balance += game.jackpot
      log('забирает джекпот ' + money(game.jackpot) + 'k')
      game.jackpot = 0
    } else log('попадает на ' + f.name)
    finish()
  }
  function chargeBank(fee, name, reason) {
    game.payment = { fee, owner: -1, name, reason }
    phase('debt', game.turn === self ? Infinity : 1300)
  }
  function payRent() {
    if (game.phase === 'debt') {
      const { fee, name, reason } = game.payment
      game.payment = null
      current().balance -= fee
      if (reason === 'tax') game.jackpot += fee
      log(name + ' · −' + money(fee) + 'k')
      if (reason === 'jail') return phase('moving', 100)
      return finish()
    }
    if (game.phase !== 'rent') return
    const { fee, owner, name } = game.payment
    current().balance -= fee
    players[owner].balance += fee
    players[owner].score += fee
    log('платит ' + money(fee) + 'k за аренду ' + name + ' → ' + players[owner].name)
    game.payment = null
    finish()
  }
  function dismiss() {
    if (game.phase !== 'chance') return
    const { amount, text, destination } = game.chance
    game.chance = null
    if (amount < 0) return chargeBank(-amount, text, 'chance')
    current().balance += amount
    if (destination != null) current().position = destination
    finish()
  }
  function purchase(f, who, price) {
    if (f.owner != null || players[who].balance < price) return
    f.owner = who
    players[who].balance -= price
    log('покупает ' + f.name + ' за ' + money(price) + 'k', who)
  }
  function buy() {
    const f = fields[current().position]
    if (game.phase !== 'buy' || current().balance < f.price) return
    purchase(f, game.turn, f.price)
    finish()
  }
  function auction() {
    if (game.phase !== 'buy') return
    const f = fields[current().position]
    log('выставляет ' + f.name + ' на аукцион. Стартовая цена ' + money(f.price) + 'k')
    game.auction = {
      field: f,
      price: f.price,
      leader: null,
      queue: players.map((_, i) => i).filter((i) => i !== game.turn),
    }
    bidder()
  }
  function bidder() {
    const a = game.auction
    if (!a.queue.length) {
      if (a.leader === null) log('Все игроки отказались участвовать в аукционе', null)
      else purchase(a.field, a.leader, a.price - 100)
      game.auction = null
      return finish()
    }
    deadline = Date.now() + 10000
    game.seconds = 10
    phase('auction', a.queue[0] === self ? Infinity : 950)
  }
  function bid(accept) {
    const a = game.auction
    if (!a) return
    const who = a.queue.shift()
    if (accept && players[who].balance >= a.price) {
      if (a.leader !== null) a.queue.push(a.leader)
      a.leader = who
      log('предлагает ' + money(a.price) + 'k', who)
      a.price += 100
    } else log('отказывается от участия в аукционе', who)
    bidder()
  }
  function tick() {
    const now = Date.now()
    game.elapsed = Math.floor((now - start) / 1000)
    game.seconds = Math.max(0, (deadline - now) / 1000)
    const timeout = timers && now >= deadline
    if (now < next && !timeout) return
    switch (game.phase) {
      case 'roll':
        game.deal = null
        roll()
        break
      case 'dice':
        if (now >= next) move()
        break
      case 'moving':
        if (now >= next) step()
        break
      case 'land':
        if (now >= next) land()
        break
      case 'chance':
        if (now >= next) dismiss()
        break
      case 'debt':
      case 'rent':
        payRent()
        break
      case 'buy':
        game.deal = null
        if (
          game.turn !== self &&
          current().balance >= fields[current().position].price &&
          Math.random() < 0.83
        )
          buy()
        else auction()
        break
      case 'auction':
        bid(
          game.auction.queue[0] !== self &&
            game.auction.price <= game.auction.field.price * 1.25 &&
            Math.random() < 0.7,
        )
        break
    }
  }
  function contract(other) {
    if (other === self || game.turn !== self || game.phase !== 'roll' || game.deal) return
    game.deal = { parties: [self, other], cash: [0, 0], selected: [], future: false, error: '' }
  }
  function tradable(f) {
    return (
      game.deal &&
      game.deal.parties.includes(f.owner) &&
      !f.mortgaged &&
      !group(f).some((x) => x.level)
    )
  }
  function toggleField(f) {
    const d = game.deal
    if (!tradable(f)) {
      d.error = 'Выберите незаложенное поле участников без построек в группе.'
      return
    }
    d.error = ''
    const i = d.selected.indexOf(f.index)
    if (i < 0) d.selected.push(f.index)
    else d.selected.splice(i, 1)
  }
  function total(side) {
    const d = game.deal
    return (
      d.cash[side] +
      d.selected.reduce(
        (sum, i) => sum + (fields[i].owner === d.parties[side] ? fields[i].price : 0),
        0,
      )
    )
  }
  function propose() {
    const d = game.deal
    if (!d) return
    if (
      d.cash.some((v, i) => !Number.isSafeInteger(v) || v < 0 || v > players[d.parties[i]].balance)
    ) {
      d.error = 'Проверьте суммы и доступный баланс.'
      return
    }
    if (!total(0) && !total(1)) {
      d.error = 'Добавьте деньги или выберите поля на доске.'
      return
    }
    if (total(0) < total(1) * 0.9) {
      d.error = players[d.parties[1]].name + ' отклоняет предложение. Увеличьте свою долю.'
      return
    }
    const delta = d.cash[1] - d.cash[0]
    players[self].balance += delta
    players[d.parties[1]].balance -= delta
    for (const i of d.selected) fields[i].owner = fields[i].owner === self ? d.parties[1] : self
    log('принимает договор', d.parties[1])
    game.deal = null
  }
  return {
    game,
    send,
    tick,
    roll,
    release,
    buy,
    payRent,
    auction,
    bid,
    dismiss,
    actions,
    manage,
    rent,
    log,
    contract,
    tradable,
    toggleField,
    total,
    propose,
  }
}

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createTable } from '../src/mocks/table.js'
import { jailToken } from '../src/assets/jailToken.js'

function setup(t, timers = true, turnSeconds) {
  let now = 0
  t.mock.method(Date, 'now', () => now)
  t.mock.method(Math, 'random', () => 0.1)
  const seats = [{ self: true }, { name: 'Bot' }]
  const board = Array.from({ length: 40 }, (_, i) => ({ name: 'Field ' + i }))
  board[2] = { name: 'Шанс' }
  board[4].tax = 2000
  board[36].tax = 1000
  for (const i of [12, 28])
    Object.assign(board[i], { group: '9', price: 1500, multipliers: [100, 250] })
  for (const i of [1, 3])
    Object.assign(board[i], { group: '1', price: 600, rent: [20, 100, 300, 900, 1600, 2500] })
  const table = createTable(seats, board, timers, turnSeconds)
  function advance(ms) {
    now += ms
    table.tick()
  }
  function landOn(i) {
    table.game.players[0].position = i - 2
    table.roll()
    advance(1150)
    advance(100)
    advance(125)
    advance(125)
  }
  return { ...table, advance, landOn }
}

test('jail and visiting have independent layouts with no overlapping discs', () => {
  for (let n = 1; n <= 5; n++) {
    const players = Array.from({ length: 2 * n }, (_, i) => ({ position: 10, jail: i < n ? 3 : 0 }))
    const points = []
    for (const p of players) {
      const style = jailToken(players, p)
      const x = parseFloat(style.left) - 595 + 15
      const y = parseFloat(style.top) + 15
      const r = Number(style.transform.slice(6, -1)) * 15
      assert.ok(Math.min(x, y, 100 - x, 100 - y) >= r)
      assert.ok((p.jail ? y - x : x - y) >= r * Math.SQRT2)
      for (const other of points) assert.ok(Math.hypot(x - other.x, y - other.y) >= 2 * r)
      points.push({ x, y })
    }
  }
})

test('ordinary roll waits for purchase then passes to next player without endTurn', (t) => {
  const { game, advance, roll, contract, actions, buy } = setup(t)
  game.fields[1].owner = 0
  roll()
  game.dice = [1, 2]
  for (const ms of [1150, 100, 125, 125, 125]) advance(ms)
  assert.equal(game.phase, 'buy')
  contract(1)
  assert.equal(game.deal, null)
  assert.deepEqual(actions(game.fields[1]), [])
  buy()
  assert.equal(game.turn, 1)
  assert.equal(game.phase, 'roll')
})

test('two doubles resolve taxes, third goes directly to jail', (t) => {
  const { game, landOn, payRent } = setup(t)
  landOn(4)
  assert.equal(game.phase, 'debt')
  assert.equal(game.players[0].balance, 15000)
  payRent()
  assert.equal(game.players[0].balance, 13000)
  landOn(36)
  assert.equal(game.players[0].balance, 13000)
  payRent()
  assert.equal(game.jackpot, 3000)
  assert.equal(game.players[0].balance, 12000)
  landOn(4)
  assert.equal(game.turn, 1)
  assert.equal(game.players[0].position, 10)
  assert.equal(game.players[0].jail, 3)
})

test('dice rent uses rates from the board for one and two active properties', (t) => {
  const { game, landOn, payRent, rent } = setup(t)
  game.fields[12].owner = 1
  landOn(12)
  assert.equal(game.payment.fee, 200)
  payRent()
  game.fields[28].owner = 1
  landOn(12)
  assert.equal(game.payment.fee, 500)
  game.fields[28].mortgaged = true
  assert.equal(rent(game.fields[12]), 100)
  game.fields[12].multipliers = [75, 150]
  assert.equal(rent(game.fields[12]), 75)
})

test('Chance resolves once on click or automatically at five seconds', (t) => {
  const { game, landOn, advance, dismiss } = setup(t)
  landOn(2)
  assert.equal(game.phase, 'chance')
  advance(4999)
  assert.ok(game.chance)
  advance(1)
  assert.equal(game.chance, null)
  landOn(2)
  dismiss()
  dismiss()
  assert.equal(game.phase, 'roll')
  assert.equal(game.players[0].balance, 16000)
})

test('purchase, group upgrades, sale, mortgage and redemption', (t) => {
  const { game, landOn, buy, manage, rent, actions } = setup(t)
  const f = game.fields[3]
  landOn(3)
  buy()
  buy()
  assert.equal(game.players[0].balance, 14400)
  assert.equal(rent(f), 20)
  assert.equal(actions(f).length, 1)
  game.fields[1].owner = 0
  assert.equal(rent(f), 40)
  manage(f, 'Дом')
  manage(f, 'Дом')
  assert.equal(f.level, 1)
  assert.ok(!actions(game.fields[1]).some((a) => a.level === 1))
  landOn(5)
  assert.ok(actions(f).some((a) => a.level === 1))
  f.level = 4
  game.players[0].balance -= 3 * 500
  manage(f, 'Отель')
  assert.equal(rent(f), 2500)
  manage(f, 'Заложить')
  assert.equal(f.mortgaged, false)
  manage(f, 'Продать отель')
  for (let i = 0; i < 4; i++) manage(f, 'Продать дом')
  manage(f, 'Заложить')
  assert.equal(rent(f), 0)
  manage(f, 'Выкупить')
  assert.equal(game.players[0].balance, 14400 - 5 * 250 + 300 - 330)
})

test('rejected offers leave ownership unchanged; accepted trades transfer cash and fields', (t) => {
  const { game, contract, toggleField, propose, total } = setup(t)
  game.fields[1].owner = 1
  contract(1)
  toggleField(game.fields[1])
  assert.equal(total(1), 600)
  propose()
  assert.ok(game.deal.error)
  assert.equal(game.fields[1].owner, 1)
  game.deal.cash[0] = 600
  propose()
  assert.equal(game.fields[1].owner, 0)
  assert.deepEqual(
    game.players.map((p) => p.balance),
    [14400, 15600],
  )
})

test('auction, bot bid and extra turn for doubles', (t) => {
  const { game, landOn, auction, advance } = setup(t)
  landOn(3)
  auction()
  advance(950)
  assert.equal(game.fields[3].owner, 1)
  assert.equal(game.players[1].balance, 14400)
  assert.equal(game.turn, 0)
  assert.equal(game.phase, 'roll')
})

test('custom turn timer resets for purchase and the next roll', (t) => {
  const { game, advance, landOn, buy } = setup(t, true, 30)
  advance(12000)
  assert.equal(game.seconds, 18)
  landOn(3)
  assert.equal(game.seconds, 30)
  advance(29000)
  assert.equal(game.phase, 'buy')
  buy()
  assert.equal(game.phase, 'roll')
  assert.equal(game.seconds, 30)
})

test('timeout rolls automatically and bots pass the turn back', (t) => {
  const { game, advance } = setup(t)
  let i = 0
  t.mock.method(Math, 'random', () => [0.01, 0.2, 0.8][i++ % 3])
  advance(65000)
  assert.equal(game.seconds, 10)
  advance(10000)
  assert.equal(game.phase, 'dice')
  for (let k = 0; k < 6 && game.phase !== 'buy'; k++) advance(1200)
  assert.equal(game.phase, 'buy')
  advance(75000)
  assert.equal(game.phase, 'auction')
  for (let k = 0; k < 30 && !game.turn; k++) advance(1200)
  assert.equal(game.turn, 1)
  for (let k = 0; k < 30 && game.turn; k++) advance(1200)
  assert.equal(game.turn, 0)
  assert.equal(game.round, 2)
})

test('untimed rooms wait for input; private and team messages target the right seats', (t) => {
  const { game, advance, send } = setup(t, false)
  advance(100000)
  assert.equal(game.phase, 'roll')
  game.players.push({}, {})
  send('both', 'team')
  send('one', 'p3')
  send('all', 'all')
  assert.deepEqual(
    game.messages.map((m) => m.recipients),
    [
      [0, 1],
      [0, 3],
      [0, 1, 2, 3],
    ],
  )
})
test('rent is transferred once, only after confirmation', (t) => {
  const { game, landOn, payRent } = setup(t)
  game.fields[3].owner = 1
  landOn(3)
  assert.equal(game.phase, 'rent')
  assert.equal(game.payment.fee, 20)
  assert.deepEqual(
    game.players.map((p) => p.balance),
    [15000, 15000],
  )
  payRent()
  payRent()
  assert.equal(game.phase, 'roll')
  assert.equal(game.payment, null)
  assert.deepEqual(
    game.players.map((p) => p.balance),
    [14980, 15020],
  )
  assert.equal(game.players[1].score, 20)
})

test('rent is paid on timeout, but mortgaged fields charge nothing', (t) => {
  const { game, landOn, advance } = setup(t)
  game.fields[3].owner = 1
  landOn(3)
  advance(75000)
  assert.equal(game.phase, 'roll')
  assert.equal(game.players[0].balance, 14980)
  game.fields[3].mortgaged = true
  landOn(3)
  assert.equal(game.phase, 'roll')
  assert.equal(game.players[0].balance, 14980)
})

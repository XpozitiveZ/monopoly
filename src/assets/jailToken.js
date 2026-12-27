// Centres in the upper-right (visiting) half of the 100 × 100 corner.
// Reflect across the diagonal for inmates, counting each half independently.
const layouts = [
  [],
  [[67, 33]],
  [
    [44, 23],
    [77, 56],
  ],
  [
    [38, 18],
    [82, 62],
    [82, 18],
  ],
  [
    [33, 15],
    [59, 41],
    [85, 67],
    [85, 15],
  ],
  [
    [29, 13],
    [58, 42],
    [87, 71],
    [62, 13],
    [87, 36],
  ],
]

export function jailToken(players, player) {
  const peers = players.filter((p) => p.position === 10 && Boolean(p.jail) === Boolean(player.jail))
  const [x, y] = layouts[peers.length][peers.indexOf(player)]
  return {
    left: 595 + (player.jail ? y : x) - 15 + 'px',
    top: (player.jail ? x : y) - 15 + 'px',
    transform: 'scale(' + (peers.length === 5 ? 0.62 : 0.74) + ')',
  }
}

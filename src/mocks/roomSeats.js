export function roomSeats(players, settings) {
  const occupants = players.filter((player) => !player.slot)
  const count = settings.teams ? 4 : settings.players
  const seats = Array.from({ length: count }, (_, index) => occupants[index] ?? { slot: 'join' })
  if (settings.teams) seats.splice(2, 0, { slot: 'vs' })
  return seats
}

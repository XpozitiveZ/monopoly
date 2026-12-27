const start =
  'За прохождение старта вы получаете 2,000k. Если остановитесь прямо здесь, получите ещё 1,000k — всего 3,000k.'
const tax = (amount) => ({
  tax: amount,
  description: 'Заплатите банку ' + amount.toLocaleString('en-US') + 'k.',
})
const multipliers = [100, 250]
const fleetRent = [250, 500, 1000, 2000]
const chance =
  'Вытяните карту «Шанс». Она может принести деньги, потребовать оплату или переместить вашу фишку.'
const police = 'Отправляйтесь прямо в тюрьму. За прохождение старта при этом деньги не начисляются.'
const jail =
  'Чтобы выйти из тюрьмы, заплатите штраф или выбросьте дубль. Если вы просто остановились здесь во время хода, вы в гостях.'
export const visiting = {
  name: 'Посещение тюрьмы',
  description: 'Вы только в гостях. Штраф платить не нужно, следующий ход проходит как обычно.',
}

export const corners = [
  {
    name: 'Парк',
    image: '/board/park.svg',
    description: 'Место для отдыха. Вы ничего не платите и не получаете.',
  },
  {
    name: 'Рулетка',
    image: '/board/roulette.svg',
    description:
      'Сделайте ставку и испытайте удачу. Результат вращения определит выигрыш или потерю ставки.',
  },
  {
    name: 'Джекпот',
    logo: 'jackpot.svg',
    description: 'Остановитесь здесь, чтобы забрать накопившийся джекпот.',
  },
  {
    name: 'Портал',
    image: '/board/wormhole.svg',
    description: 'Портал позволяет переместить фишку на другое доступное поле.',
  },
]

export const groups = [
  'Автомобили',
  'Мода',
  'Спорт',
  'Социальные сети',
  'Напитки',
  'Авиакомпании',
  'Фастфуд',
  'Отели',
  'Электроника',
  'Видеоигры',
]

// Preview amounts in k. Rent arrays run from the base rate to the fifth upgrade.
export const fields = [
  { name: 'Старт', logo: 'start.png', description: start },
  {
    name: 'Chanel',
    group: '1',
    price: 600,
    logo: 'chanel.svg',
    rent: [20, 100, 300, 900, 1600, 2500],
  },
  { name: 'Шанс', logo: 'chance.png', description: chance },
  {
    name: 'Hugo Boss',
    group: '1',
    price: 600,
    logo: 'hugo_boss.svg',
    rent: [40, 200, 600, 1800, 3200, 4500],
  },
  { name: 'Подоходный налог', logo: 'tax_income.png', ...tax(2000) },
  { name: 'Mercedes-Benz', group: '0', fleetRent, price: 2000, logo: 'mercedes.svg' },
  {
    name: 'Adidas',
    group: '2',
    price: 1000,
    logo: 'adidas.svg',
    rent: [60, 300, 900, 2700, 4000, 5500],
  },
  { name: 'Шанс', logo: 'chance.png', description: chance },
  {
    name: 'Puma',
    group: '2',
    price: 1000,
    logo: 'puma.svg',
    rent: [60, 300, 900, 2700, 4000, 5500],
  },
  {
    name: 'Lacoste',
    group: '2',
    price: 1200,
    logo: 'lacoste.svg',
    rent: [80, 400, 1000, 3000, 4500, 6000],
  },
  { name: 'Тюрьма', description: jail },
  {
    name: 'Circle Plus',
    group: '3',
    price: 1400,
    logo: 'circle-plus.svg',
    rent: [100, 500, 1500, 4500, 6250, 7500],
  },
  { name: 'Rockstar Games', group: '9', multipliers, price: 1500, logo: 'rockstar_games.svg' },
  {
    name: 'Friender',
    group: '3',
    price: 1400,
    logo: 'friender.svg',
    rent: [100, 500, 1500, 4500, 6250, 7500],
  },
  {
    name: 'Chirp',
    group: '3',
    price: 1600,
    logo: 'chirp.svg',
    rent: [120, 600, 1800, 5000, 7000, 9000],
  },
  { name: 'Audi', group: '0', fleetRent, price: 2000, logo: 'audi.svg' },
  {
    name: 'Coca-Cola',
    group: '4',
    price: 1800,
    logo: 'coca_cola.svg',
    rent: [140, 700, 2000, 5500, 7500, 9500],
  },
  { name: 'Шанс', logo: 'chance.png', description: chance },
  {
    name: 'Pepsi',
    group: '4',
    price: 1800,
    logo: 'pepsi.svg',
    rent: [140, 700, 2000, 5500, 7500, 9500],
  },
  {
    name: 'Fanta',
    group: '4',
    price: 2000,
    logo: 'fanta.svg',
    rent: [160, 800, 2200, 6000, 8000, 10000],
  },
  corners[2],
  {
    name: 'American Airlines',
    group: '5',
    price: 2200,
    logo: 'american_airlines.svg',
    rent: [180, 900, 2500, 7000, 8750, 10500],
  },
  { name: 'Шанс', logo: 'chance.png', description: chance },
  {
    name: 'Lufthansa',
    group: '5',
    price: 2200,
    logo: 'lufthansa.svg',
    rent: [180, 900, 2500, 7000, 8750, 10500],
  },
  {
    name: 'British Airways',
    group: '5',
    price: 2400,
    logo: 'british_airways.svg',
    rent: [200, 1000, 3000, 7500, 9250, 11000],
  },
  { name: 'Ford', group: '0', fleetRent, price: 2000, logo: 'ford.svg' },
  {
    name: 'MAX Burgers',
    group: '6',
    price: 2600,
    logo: 'max_burgers.svg',
    rent: [220, 1100, 3300, 8000, 9750, 11500],
  },
  {
    name: 'Burger King',
    group: '6',
    price: 2600,
    logo: 'burger_king.svg',
    rent: [220, 1100, 3300, 8000, 9750, 11500],
  },
  { name: 'Rovio', group: '9', multipliers, price: 1500, logo: 'rovio.svg' },
  {
    name: 'KFC',
    group: '6',
    price: 2800,
    logo: 'kfc.svg',
    rent: [240, 1200, 3600, 8500, 10250, 12000],
  },
  { name: 'Полицейский', logo: 'goToJail.png', description: police },
  {
    name: 'Holiday Inn',
    group: '7',
    price: 3000,
    logo: 'holiday_inn.svg',
    rent: [260, 1300, 3900, 9000, 11000, 12750],
  },
  {
    name: 'Radisson Blu',
    group: '7',
    price: 3000,
    logo: 'radisson_blu.svg',
    rent: [260, 1300, 3900, 9000, 11000, 12750],
  },
  { name: 'Шанс', logo: 'chance_rotated.png', description: chance },
  {
    name: 'Novotel',
    group: '7',
    price: 3200,
    logo: 'novotel.svg',
    rent: [280, 1500, 4500, 10000, 12000, 14000],
  },
  { name: 'Land Rover', group: '0', fleetRent, price: 2000, logo: 'land_rover.svg' },
  { name: 'Налог на роскошь', logo: 'tax_luxury.png', ...tax(1000) },
  {
    name: 'Apple',
    group: '8',
    price: 3500,
    logo: 'apple.svg',
    rent: [350, 1750, 5000, 11000, 13000, 15000],
  },
  { name: 'Шанс', logo: 'chance_rotated.png', description: chance },
  {
    name: 'Nokia',
    group: '8',
    price: 4000,
    logo: 'nokia.svg',
    rent: [500, 2000, 6000, 14000, 17000, 20000],
  },
]

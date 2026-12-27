<script setup>
import { computed, ref } from 'vue'
import { money } from '@/mocks/table'

const props = defineProps({ game: { type: Object, required: true } })
const emit = defineEmits(['action'])
const player = computed(() => props.game.players[props.game.turn])
const mine = computed(() => props.game.self === props.game.turn)
const step = props.game.stakeStep ?? 100
const stake = ref(step)
const max = computed(() =>
  Math.min(props.game.maxStake ?? 1000, Math.floor(player.value.balance / step) * step),
)
const slots = [
  0, 32, 15, 19, 4, 21, 2, 25, 17, 34, 6, 27, 13, 36, 11, 30, 8, 23, 10, 5, 24, 16, 33, 1, 20, 14,
  31, 9, 22, 18, 29, 7, 28, 12, 35, 3, 26,
]
const angle = computed(() =>
  props.game.wheel ? 1080 - (slots.indexOf(props.game.wheel.number) * 360) / 37 : 0,
)
</script>

<template>
  <section class="corner" :inert="game.offline || game.busy">
    <template v-if="game.phase === 'portal'">
      <h3>Портал</h3>
      <p>
        {{
          mine
            ? 'Выберите компанию здесь или на поле. Бонуса за старт не будет.'
            : player.name + ' выбирает направление.'
        }}
      </p>
      <div class="destinations">
        <button
          v-for="i in game.portal"
          :key="i"
          :disabled="!mine"
          @click="emit('action', { type: 'jump', fieldIndex: i })"
        >
          <img :src="'/board/' + game.fields[i].logo" alt="" />
          <strong>{{ game.fields[i].name }}</strong>
          <small>{{
            game.fields[i].owner == null
              ? 'Покупка · ' + money(game.fields[i].price) + 'k'
              : game.players[game.fields[i].owner].name
          }}</small>
        </button>
      </div>
    </template>
    <div v-else class="roulette">
      <div class="wheel">
        <svg
          viewBox="-80 -80 160 160"
          aria-hidden="true"
          :style="{ transform: 'rotate(' + angle + 'deg)' }"
        >
          <circle r="80" fill="#252c32" />
          <g v-for="(n, k) in slots" :key="n" :transform="'rotate(' + (k * 360) / 37 + ')'">
            <path
              d="M-6.45 -76H6.45L4.1 -48H-4.1Z"
              :fill="n === 0 ? '#37bc9d' : k % 2 ? '#da4553' : '#363d46'"
            />
            <text y="-59" fill="white" text-anchor="middle" font-size="8">{{ n }}</text>
          </g>
          <circle r="45" fill="none" stroke="#f6bb43" stroke-width="2" />
        </svg>
        <strong>{{ game.wheel?.number ?? '?' }}</strong>
      </div>
      <div class="bet">
        <h3>Рулетка</h3>
        <template v-if="game.wheel">
          <p>
            Выпало {{ game.wheel.number }} ·
            {{ { green: 'Зеро', red: 'Красное', black: 'Чёрное' }[game.wheel.color] }}
          </p>
          <strong class="amount" :class="{ loss: game.wheel.amount < 0 }"
            >{{ game.wheel.amount > 0 ? '+' : '' }}{{ money(game.wheel.amount) }}k</strong
          >
        </template>
        <p v-else-if="!mine">{{ player.name }} выбирает ставку.</p>
        <p v-else-if="max < step">Для ставки нужно не менее {{ step }}k.</p>
        <template v-else>
          <p>Выигрыш 1:1. При нуле ставка сгорает.</p>
          <label
            >Ставка <strong>{{ money(stake) }}k</strong>
            <input
              v-model.number="stake"
              type="range"
              :min="step"
              :max="max"
              :step="step"
              :disabled="max === step"
            />
          </label>
          <div class="colors">
            <button class="red" @click="emit('action', { type: 'spin', color: 'red', stake })">
              Красное
            </button>
            <button class="black" @click="emit('action', { type: 'spin', color: 'black', stake })">
              Чёрное
            </button>
          </div>
        </template>
      </div>
    </div>
    <button v-if="mine && !game.wheel" class="skip" @click="emit('action', { type: 'skipCorner' })">
      Отказаться
    </button>
    <button v-else-if="mine" class="skip" @click="emit('action', { type: 'dismissWheel' })">
      Продолжить
    </button>
  </section>
</template>

<style scoped>
.corner {
  flex: none;
  padding: 14px;
  background: var(--color-block-bg);
  color: var(--color-font);
  border-radius: 5px;
  box-shadow: 0 0 15px #0008;
}
h3 {
  margin: 0;
  font-size: 19px;
  font-weight: 600;
}
p,
small {
  font-size: 13px;
  color: var(--color-font-2);
}
p {
  margin: 6px 0 10px;
}
button {
  border: none;
  border-radius: 5px;
  padding: 8px;
  font: inherit;
  font-weight: 600;
  color: inherit;
  cursor: pointer;
  background: #aab2bd29;
}
button:enabled:hover {
  filter: brightness(0.92);
}
button:disabled {
  cursor: default;
}
.destinations,
.roulette,
.colors {
  display: flex;
  gap: 10px;
}
.destinations button,
.colors button,
.bet {
  min-width: 0;
  flex: 1;
}
.destinations button {
  display: grid;
  align-content: start;
  justify-items: center;
  gap: 5px;
  overflow-wrap: anywhere;
  font-size: 13px;
}
.destinations img {
  width: 86px;
  height: 41px;
  padding: 4px;
  object-fit: contain;
  background: white;
  border-radius: 4px;
}
.destinations small {
  font-size: 11px;
}
.skip {
  width: 100%;
  margin-top: 12px;
}
.roulette {
  align-items: center;
  gap: 18px;
}
.wheel {
  width: 146px;
  position: relative;
  display: grid;
  place-items: center;
}
.wheel svg {
  width: 100%;
  transition: transform 1.4s cubic-bezier(0.15, 0.55, 0.2, 1);
}
.wheel strong {
  position: absolute;
  font-size: 28px;
  color: #fff;
}
.wheel:after {
  content: '';
  position: absolute;
  top: -3px;
  border: 6px solid transparent;
  border-top: 12px solid #f6bb43;
}
input {
  display: block;
  width: 100%;
  margin: 8px 0 12px;
  accent-color: #37bc9d;
}
.red,
.black {
  color: white;
  background: #da4553;
}
.black {
  background: #363d46;
}
.amount {
  color: #37bc9d;
  font-size: 26px;
}
.amount.loss {
  color: #da4553;
}
@media (prefers-reduced-motion: reduce) {
  .wheel svg {
    transition: none;
  }
}
</style>

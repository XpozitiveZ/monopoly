<script setup>
import { computed, ref, onUnmounted } from 'vue'
const props = defineProps({ game: Object, progress: Number })
const emit = defineEmits(['action', 'highlight'])
const mine = computed(() => props.game.self === props.game.turn)
const bullets = ref(1)
const faces = ref([])
const result = computed(() => props.game.wheel)
const count = computed(() => result.value?.bullets || bullets.value)
const selected = computed(() => result.value?.faces || faces.value)
const jackpot = computed(() => props.game.phase === 'jackpot' || !!result.value?.faces)
const elapsed = computed(() => {
  if (!result.value) return 0
  const duration = jackpot.value ? 3 : 4
  return props.progress != null
    ? props.progress * duration
    : Math.max(0, duration - props.game.seconds)
})
const revealed = computed(() => elapsed.value >= (jackpot.value ? 1.45 : 2.7))
const angle = computed(
  () =>
    (1440 - (result.value?.number ?? 0) * 60) * (1 - (1 - Math.min(elapsed.value / 1.65, 1)) ** 3),
)
const aim = computed(() => Math.min(1, Math.max(0, (elapsed.value - 1.6) / 0.72)))
function toggle(n) {
  faces.value = faces.value.includes(n) ? faces.value.filter((x) => x !== n) : [...faces.value, n]
}
function act(type, params = {}) {
  if (mine.value) emit('action', { type, ...params })
}
onUnmounted(() => emit('highlight', null))
</script>
<template>
  <section class="corner" :inert="game.offline || game.busy" @click.stop>
    <template v-if="game.phase === 'portalOffer' || game.phase === 'portal'">
      <h3>Портал</h3>
      <template v-if="!game.portal">
        <p>Три направления бесплатно. После открытия нужно выбрать одно.</p>
        <div class="cards"><div v-for="i in 3" :key="i" class="back">?</div></div>
        <div v-if="mine" class="row">
          <button @click="act('skipCorner')">Отказаться</button
          ><button class="primary" @click="act('openPortal')">Открыть</button>
        </div>
      </template>
      <template v-else>
        <p>
          {{ mine ? 'Куда отправимся?' : game.players[game.turn].name + ' выбирает направление' }}
        </p>
        <div class="cards" @mouseleave="emit('highlight', null)">
          <button
            v-for="k in game.portal"
            :key="k"
            :disabled="!mine"
            @mouseenter="emit('highlight', k)"
            @mouseleave="emit('highlight', null)"
            @focus="emit('highlight', k)"
            @blur="emit('highlight', null)"
            @click="act('jump', { fieldIndex: k })"
          >
            <img v-if="game.fields[k].logo" :src="'/board/' + game.fields[k].logo" alt="" />
            <b v-else>№ {{ k }}</b
            ><span>{{ game.fields[k].name }}</span>
          </button>
          <button
            v-if="mine && game.portal.length < 39"
            class="plus"
            :disabled="!game.allowedActions.includes('addDirection')"
            @click="act('addDirection')"
          >
            <b>＋</b>500k
          </button>
        </div>
      </template>
    </template>
    <template v-else-if="jackpot">
      <h3>Джекпот</h3>
      <p>Один бросок. Каждая дополнительная грань уменьшает приз на 1 000k.</p>
      <div class="row">
        <button
          v-for="n in 6"
          :key="n"
          class="die"
          :class="{ primary: selected.includes(n) }"
          :aria-pressed="selected.includes(n)"
          :aria-label="'Грань ' + n"
          :disabled="!!result || !mine"
          @click="toggle(n)"
        >
          {{ String.fromCodePoint(9855 + n) }}
        </button>
      </div>
      <div v-if="result" class="outcome" aria-live="polite">
        <span :style="{ transform: 'rotate(' + (revealed ? 720 : elapsed * 500) + 'deg)' }">{{
          String.fromCodePoint(
            9855 + (revealed ? result.number : 1 + (Math.floor(elapsed * 13) % 6)),
          )
        }}</span>
        {{ revealed ? (result.amount ? '+' + result.amount + 'k' : 'Мимо') : 'Бросок…' }}
      </div>
      <button
        v-else-if="mine"
        class="primary"
        :disabled="!faces.length"
        @click="act('jackpot', { faces })"
      >
        {{ faces.length ? 'Бросить · ' + (7 - faces.length) * 1000 + 'k' : 'Выберите грани' }}
      </button>
    </template>
    <template v-else>
      <h3>Рулетка</h3>
      <p>Выстрел — выбывание. Осечка — выигрыш.</p>
      <svg viewBox="0 0 300 128" role="img" :aria-label="'Рулетка: патронов ' + count + ' из 6'">
        <defs>
          <linearGradient id="steel" x2="0" y2="1">
            <stop stop-color="#b7c8db" />
            <stop offset=".45" stop-color="#647892" />
            <stop offset="1" stop-color="#27354b" />
          </linearGradient>
          <radialGradient id="brass">
            <stop stop-color="#ffe8a6" />
            <stop offset=".55" stop-color="#c88a32" />
            <stop offset=".85" stop-color="#ffe3a1" />
            <stop offset="1" stop-color="#97551b" />
          </radialGradient>
        </defs>
        <g
          :transform="
            'translate(' +
            (103 + aim * 47) +
            ' 55) translate(0 ' +
            (result?.shot && elapsed >= 2.7 && elapsed < 2.9 ? -6 : 0) +
            ')'
          "
        >
          <g :transform="'scale(' + (1 - aim * 0.98) + ' 1)'">
            <path
              fill="#51332c"
              stroke="#283549"
              stroke-width="5"
              d="M-31 6L5 16L-13 65Q-36 70 -53 56Z"
            />
            <path stroke="#647892" stroke-width="5" fill="none" d="M-4 12Q18 61 48 10" />

            <path
              fill="url(#steel)"
              stroke="#243449"
              stroke-width="3"
              d="M-51 -31L-30 -20L31 -20L31 -28H144L151 -36H159V4H46L33 18H-40Z"
            />
            <rect x="45" y="-20" width="109" height="5" rx="2" fill="#25364e" />
          </g>
          <g :transform="'rotate(' + angle + ')'">
            <circle r="49" fill="url(#steel)" stroke="#26364a" stroke-width="3" />
            <circle r="41" fill="#36485e" stroke="#a1b2c4" />
            <circle r="7" fill="url(#steel)" />
            <g v-for="n in 6" :key="n" :transform="'rotate(' + n * 60 + ') translate(0 -27)'">
              <circle r="12" fill="#101826" stroke="#77899c" stroke-width="2" />
              <circle class="round" :class="{ loaded: n <= count }" r="11" fill="url(#brass)" />
            </g>
          </g>
          <g :transform="'translate(' + (1 - aim) * 33 + ' 47)'">
            <path
              d="M-23 -4 Q-16 29 5 20 Q20 16 21 -4"
              fill="none"
              stroke="#647892"
              stroke-width="4"
            />
            <path
              :transform="
                'rotate(' + Math.max(0, Math.min(1, (elapsed - 2.33) / 0.36)) * 36 + ' 4 0)'
              "
              d="M4 -2Q-4 8 5 14"
              stroke="#97a6be"
              stroke-width="5"
              fill="none"
            />
          </g>
          <g :opacity="aim" :transform="'translate(' + (1 - aim) * 135 + ' 0)'">
            <circle r="32" fill="url(#steel)" />
            <circle r="23" fill="#0c1421" stroke="#26374c" stroke-width="5" />
            <circle v-if="result?.shot && elapsed >= 2.7 && elapsed < 2.95" r="37" fill="#ffd675" />
          </g>
        </g>
      </svg>
      <div v-if="result" class="outcome" aria-live="polite">
        {{
          revealed
            ? result.shot
              ? 'Выстрел · выбывание'
              : 'Осечка · +' + result.amount + 'k'
            : 'Вращение…'
        }}
      </div>
      <template v-else-if="mine">
        <div class="row">
          <button :disabled="bullets === 1" aria-label="Убрать патрон" @click="bullets--">−</button
          ><strong>{{ bullets }} / 6 · {{ bullets * 1000 }}k</strong
          ><button :disabled="bullets === 5" aria-label="Добавить патрон" @click="bullets++">
            +
          </button>
        </div>
        <div class="row">
          <button @click="act('skipCorner')">Отказаться</button
          ><button class="primary" @click="act('spin', { bullets })">Крутить</button>
        </div>
      </template>
    </template>
    <button v-if="mine && revealed" class="primary" @click="act('dismissWheel')">Продолжить</button>
    <p v-if="!mine && !result && game.phase !== 'portal'">
      Ходит {{ game.players[game.turn].name }}
    </p>
  </section>
</template>
<style scoped>
.corner {
  background: var(--color-block-bg);
  color: var(--color-font);
  padding: 14px;
  border-radius: 7px;
  box-shadow: 0 4px 18px #0005;
  text-align: center;
}
h3,
p {
  margin: 0 0 8px;
}
p {
  font-size: 13px;
  color: var(--color-font-2);
}
button,
.back {
  border: none;
  border-radius: 6px;
  padding: 9px 13px;
  font: inherit;
  font-weight: 600;
  color: inherit;
  cursor: pointer;
  background: #9aa8bb29;
}
button:disabled {
  cursor: default;
}
button:not(.die):disabled {
  opacity: 0.55;
}
button:enabled:hover,
button:focus-visible {
  outline: 2px solid #9a7bea;
  outline-offset: -2px;
}
.primary {
  background: #795ac8;
  color: white;
}
.row,
.cards,
.outcome {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  margin: 9px 0;
}
.cards {
  max-height: 250px;
  overflow: auto;
  flex-wrap: wrap;
  padding: 3px;
}
.cards button,
.back {
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  gap: 6px;
  width: 92px;
  height: 98px;
  font-size: 12px;
  padding: 4px;
  overflow-wrap: anywhere;
}
.cards img {
  width: 62px;
  height: 45px;
  object-fit: contain;
}
.cards .plus {
  border: 2px dashed #9a7bea;
  color: #9a7bea;
}
.back,
.plus b {
  font-size: 28px;
}
.back {
  background: radial-gradient(ellipse, #9873dc, #49328e);
  box-shadow: inset 0 0 0 3px #ffffff38;
  color: white;
  cursor: default;
}
.die,
.outcome span {
  font-size: 38px;
  line-height: 1;
  padding: 3px 6px;
}
.outcome {
  font-weight: bold;
  font-size: 18px;
}
svg {
  display: block;
  width: 270px;
  max-width: 100%;
  margin: auto;
}
.round {
  transform: translateY(-28px) scale(0.4);
  opacity: 0;
  transition:
    transform 0.23s,
    opacity 0.2s;
}
.loaded {
  transform: none;
  opacity: 1;
}
@media (prefers-reduced-motion: reduce) {
  .round {
    transition: none;
  }
  svg {
    display: none;
  }
}
</style>

<script setup>
import { computed } from 'vue'
import { groups } from '@/assets/board'

const props = defineProps({
  field: { type: Object, required: true },
  index: Number,
  actions: Array,
  owner: String,
  mortgageTerm: Number,
  readonly: Boolean,
})
defineEmits(['close', 'manage'])

const position = computed(() => {
  const i = props.index
  const side = Math.floor(i / 10)
  const center = i % 10 ? 127.5 + ((i % 10) - 1) * 55 : 50
  const along = side < 2 ? center : 695 - center
  const x = [along, 480, along, 215][side]
  const y = [110, along, 585, along][side]
  return {
    left: Math.max(110, Math.min(380, x - 102.5)) + 'px',
    top: Math.max(110, Math.min(585, y)) + 'px',
    transform: 'translateY(' + -100 * Math.max(0, Math.min(1, (y - 110) / 475)) + '%)',
  }
})

const rates = computed(() => {
  const { fleetRent, multipliers, rent } = props.field
  if (fleetRent || multipliers)
    return (fleetRent ?? multipliers).map((value, i) => [
      i ? i + 1 + ' компании' : '1 компания',
      multipliers ? '× ' + value : value,
    ])
  if (!rent) return []
  return [
    ['Аренда', rent[0]],
    ['Монополия', rent[0] * 2],
    ...rent.slice(1).map((value, i) => [i === 4 ? '★' : '★'.repeat(i + 1), value]),
  ]
})
</script>

<template>
  <section
    class="TableFieldcard"
    role="dialog"
    :aria-label="field.name"
    :style="position"
    @click.stop
  >
    <div class="TableFieldcard-top" :class="'_mnpl_color_' + field.group">
      <button v-if="!readonly" aria-label="Закрыть" @click="$emit('close')">×</button>
      <div class="TableFieldcard-top-main">{{ field.name }}</div>
      <div class="TableFieldcard-top-sub">{{ groups[field.group] || 'Особое поле' }}</div>
    </div>
    <div class="TableFieldcard-data">
      <div v-if="owner">
        {{ owner }} ·
        {{
          field.mortgaged
            ? field.mortgageTurns
              ? 'До потери: ' + field.mortgageTurns + ' ход.'
              : 'В залоге'
            : field.level === 5
              ? 'Отель'
              : field.level
                ? 'Домов: ' + field.level
                : 'В собственности'
        }}
      </div>
      <div v-if="actions.length" class="management">
        <button
          v-for="a in actions"
          :key="a.label"
          :class="{ sale: a.cost < 0 }"
          @click="$emit('manage', a.label)"
        >
          {{ a.label }} {{ a.cost < 0 ? '+' : '−' }}{{ Math.abs(a.cost) }}k
        </button>
      </div>
      <div
        v-if="mortgageTerm && actions.some((a) => a.type === 'mortgage')"
        class="TableFieldcard-data-rich"
      >
        На выкуп — {{ mortgageTerm }} своих ходов. Дубли не считаются.
      </div>
      <div v-if="field.description" class="TableFieldcard-data-rich">{{ field.description }}</div>
      <template v-else>
        <div class="TableFieldcard-data-rows">
          <div>
            <span>Стоимость</span
            ><span class="_value _type_money">{{ field.price.toLocaleString('en-US') }}</span>
          </div>
          <div v-if="field.rent">
            <span>Филиал</span
            ><span class="_value _type_money">{{
              (field.buildCost ?? Math.ceil(field.group / 2) * 500).toLocaleString('en-US')
            }}</span>
          </div>
        </div>
        <div v-if="!field.rent">
          {{
            field.group === '9'
              ? 'Аренда: сумма на кубиках × коэффициент'
              : 'Аренда по числу компаний'
          }}
        </div>
        <div class="TableFieldcard-data-rows">
          <div v-for="([label, amount], i) in rates" :key="i">
            <span class="_title"
              ><span
                :class="{ gold: i === 6 }"
                :aria-label="i > 1 && field.rent ? i - 1 + ' ур.' : undefined"
                >{{ label }}</span
              ></span
            >
            <span class="_value" :class="{ _type_money: typeof amount === 'number' }">{{
              amount.toLocaleString('en-US')
            }}</span>
          </div>
        </div>
        <div class="TableFieldcard-data-rows">
          <div>
            <span>Залог</span
            ><span class="_value _type_money">{{
              (field.mortgageValue ?? field.price / 2).toLocaleString('en-US')
            }}</span>
          </div>
          <div>
            <span>Выкуп</span
            ><span class="_value _type_money">{{
              (field.redeemCost ?? Math.round(field.price * 0.55)).toLocaleString('en-US')
            }}</span>
          </div>
        </div>
      </template>
    </div>
  </section>
</template>

<style scoped src="@/assets/css/field-card.css"></style>
<style scoped>
.management {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.management button {
  background: #8cc152;
  color: white;
  border: 0;
  border-radius: 5px;
  cursor: pointer;
  padding: 6px;
  flex: auto;
  font-size: 12px;
}
.management .sale {
  background: #da4553;
}
.TableFieldcard {
  background: var(--color-block-bg);
  border-radius: 5px;
}
.TableFieldcard-top {
  background: #496683;
}
.TableFieldcard-top button {
  float: right;
  color: white;
  background: none;
  border: none;
  font-size: 20px;
  cursor: pointer;
  padding: 0 0 0 5px;
}
.TableFieldcard-data-rich {
  line-height: 1.5;
}
.gold {
  color: #f6bb43;
  font-size: 18px;
}
</style>

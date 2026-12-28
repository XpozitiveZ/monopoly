<script setup>
import { computed, ref } from 'vue'
import { money } from '@/mocks/table'
const props = defineProps({ table: Object, offer: Object })
const { game, propose, toggleField } = props.table
const { players, fields } = game
const deal = computed(() => {
  const d = props.offer
  if (!d) return game.deal
  return { parties: [d.from, d.to], cash: [d.give.cash, d.receive.cash] }
})
function companies(side) {
  if (props.offer) {
    const terms = side ? props.offer.receive : props.offer.give
    return terms.fields.map((i) => fields[i])
  }
  return fields.filter(
    (f) => f.owner === deal.value.parties[side] && deal.value.selected.includes(f.index),
  )
}
function total(side) {
  if (!props.offer) return props.table.total(side)
  return companies(side).reduce(
    (sum, f) => sum + (f.mortgaged ? f.mortgageValue : f.price),
    deal.value.cash[side],
  )
}
const editing = ref(null)
function update(side, event) {
  deal.value.cash[side] = Math.max(0, Math.trunc(Number(event.target.value) || 0))
  deal.value.error = ''
}
</script>
<template>
  <section class="TableContract" role="dialog" aria-label="Договор" @click.stop>
    <div class="TableContract-top">
      <div class="TableContract-top-title">Договор</div>
      <button
        v-if="!offer"
        class="TableContract-top-close"
        aria-label="Закрыть договор"
        @click="game.deal = null"
      ></button>
    </div>
    <div class="TableContract-content">
      <div class="TableContract-content-head">
        <div v-for="(id, side) in deal.parties" :key="id" :class="'_user_index_' + id">
          <div
            class="_avatar"
            :style="
              players[id].avatar ? { backgroundImage: 'url(' + players[id].avatar + ')' } : {}
            "
          >
            <i v-if="!players[id].avatar" class="ion-person"></i>
          </div>
          <div class="_info">
            <div class="_nick">{{ side || offer ? players[id].name : 'Вы' }}</div>
            <div class="_subtitle">
              {{ side ? 'отдаёт' : offer ? 'предлагает' : 'предлагаете' }}
            </div>
          </div>
        </div>
      </div>
      <div class="TableContract-content-list">
        <div v-for="(id, side) in deal.parties" :key="id">
          <div class="scr-content">
            <div
              class="_one _cash"
              :class="{ _clickable: !offer }"
              @click="!offer && (editing = side)"
            >
              <div class="_image"></div>
              <div class="_info">
                <div class="_title">
                  <span v-if="offer">{{ money(deal.cash[side]) }}k</span>
                  <input
                    v-else-if="editing === side"
                    :ref="(el) => el?.focus()"
                    type="number"
                    min="0"
                    :max="players[id].balance"
                    :value="deal.cash[side]"
                    :aria-label="'Наличные: ' + players[id].name"
                    @input="update(side, $event)"
                    @blur="editing = null"
                    @keydown.enter="$event.target.blur()"
                  />
                  <button v-else>{{ money(deal.cash[side]) }}k <i class="_edit"></i></button>
                </div>
                <div class="_subtitle">Наличные</div>
              </div>
            </div>
            <div
              v-for="f in companies(side)"
              :key="f.index"
              class="_one _field"
              :class="{ _deletable: !offer }"
              :title="offer ? undefined : 'Убрать из договора'"
              @click="!offer && toggleField(f)"
            >
              <div class="_image" :style="{ backgroundImage: 'url(/board/' + f.logo + ')' }"></div>
              <div class="_info">
                <div class="_title">{{ f.name }}</div>
                <div class="_subtitle">
                  {{ f.mortgaged ? 'Залог · ' : ''
                  }}{{ money(f.mortgaged ? f.mortgageValue : f.price) }}k
                </div>
              </div>
              <span v-if="!offer">×</span>
            </div>
          </div>
        </div>
      </div>
      <small v-if="!offer" :class="{ error: deal.error }" role="status">{{
        deal.error ||
        (deal.future
          ? 'На поле показаны цвета после обмена'
          : 'Выберите поля на доске. Разница — до 50% большей суммы.')
      }}</small>
      <div class="TableContract-content-bottom">
        <div class="_sum">{{ money(total(0)) }}</div>
        <div class="_text">Общая сумма</div>
        <div class="_sum">{{ money(total(1)) }}</div>
      </div>
    </div>
    <div v-if="!offer" class="TableContract-actions">
      <button class="_button" @click="propose">Предложить</button
      ><button
        class="_future"
        :class="{ _active: deal.future }"
        @click="deal.future = !deal.future"
      >
        Future
      </button>
    </div>
  </section>
</template>
<style scoped src="@/assets/css/table-contract.css"></style>
<style scoped>
.TableContract {
  inset: 101px;
  border-radius: 4px;
}
button {
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  cursor: pointer;
  padding: 0;
  border-radius: 5px;
}
.scr-content {
  height: 100%;
  overflow: auto;
}
.TableContract-content {
  min-height: 0;
}
small {
  text-align: center;
  color: #939ba6;
}
.error {
  color: #da4553;
}
._avatar {
  display: grid;
  place-items: center;
  background-color: #ccc;
  font-size: 20px;
}
</style>

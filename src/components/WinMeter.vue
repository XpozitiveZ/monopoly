<script setup>
import { computed, ref } from 'vue'
const props = defineProps({
  players: Array,
  forecast: Object,
  teams: Boolean,
  unavailable: Boolean,
  finished: Boolean,
})
const colors = ['#e87c7e', '#6dc1ef', '#a3da83', '#c6a1ec', '#e5b472']
const show = ref(false)
const rows = computed(() => {
  const parts = props.forecast?.teams ?? []
  const values = parts.map((x) => 100 * x.share)
  const rounded = values.map(Math.floor)
  const order = values
    .map((v, i) => i)
    .sort((a, b) => values[b] - rounded[b] - (values[a] - rounded[a]))
  for (const i of order.slice(0, 100 - rounded.reduce((a, b) => a + b, 0))) rounded[i]++
  const active = parts.map((x) =>
    props.players.some((p) => p.team === x.team && p.status === 'active'),
  )
  const ongoing = !props.finished && active.filter(Boolean).length > 1
  return parts.map((x, i) => ({
    ...x,
    percent:
      ongoing && active[i] && x.share < 0.01
        ? '<1%'
        : ongoing && x.share > 0.99
          ? '>99%'
          : Math.max(ongoing && active[i] ? 1 : 0, Math.min(ongoing ? 99 : 100, rounded[i])) + '%',
    visible: ongoing ? active[i] : x.share > 0,
    color: colors[props.teams ? x.team * 2 : x.team],
    name: props.players
      .filter((p) => p.team === x.team)
      .map((p) => p.name)
      .join(' + '),
  }))
})
const label = computed(() =>
  rows.value.length
    ? rows.value.map((r) => r.name + ' ' + r.percent).join(', ')
    : props.unavailable
      ? 'Недостаточно данных'
      : 'Расчёт шансов…',
)
</script>
<template>
  <aside
    class="meter"
    @mouseenter="show = true"
    @mouseleave="show = false"
    @keydown.esc="show = false"
    @click.stop
  >
    <button
      type="button"
      class="track"
      :aria-label="'Оценка победы: ' + label"
      :aria-expanded="show"
      @focus="show = true"
      @blur="show = false"
      @click="show = true"
    >
      <span
        v-for="r in rows"
        :key="r.team"
        :style="{
          height: r.share * 100 + '%',
          minHeight: r.visible ? '26px' : '0',
          background: r.color,
        }"
        ><b v-if="r.visible">{{ r.percent }}</b></span
      >
      <small v-if="!rows.length">{{ label }}</small>
    </button>
    <div v-if="show" class="detail">
      <strong>Шансы на победу</strong>
      <div v-for="r in rows" :key="r.team" class="line">
        <i :style="{ background: r.color }"></i><span>{{ r.name }}</span
        ><b>{{ r.percent }}</b>
      </div>
      <small v-if="forecast">Симуляций: {{ forecast.completed }} · прогноз</small>
      <small v-else>{{ label }}</small>
    </div>
  </aside>
</template>
<style scoped>
.meter {
  position: absolute;
  right: 9px;
  top: 22px;
  bottom: 22px;
  width: 32px;
  z-index: 20;
}
.track {
  border: 0;
  display: flex;
  flex-direction: column;
  align-items: stretch;
  justify-content: center;
  padding: 0;
  width: 100%;
  height: 100%;
  overflow: hidden;
  border-radius: 7px;
  background: #ffffff16;
  color: #fff;
  cursor: help;
  font: 600 11px/1.1 sans-serif;
}
.track span {
  display: grid;
  place-items: center;
  overflow: hidden;
  color: #16222b;
  flex-shrink: 1;
  transition: height 0.45s ease;
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}
.track small {
  writing-mode: vertical-rl;
  align-self: center;
  letter-spacing: 1px;
  font-size: 12px;
}
.detail {
  position: absolute;
  right: 40px;
  top: 50%;
  transform: translateY(-50%);
  background: #192126;
  color: white;
  width: 230px;
  padding: 14px;
  border: 1px solid #ffffff24;
  border-radius: 8px;
  box-shadow: 0 6px 24px #0005;
  font-size: 14px;
  pointer-events: none;
}
.detail small {
  display: block;
  color: #bbc6cd;
  margin-top: 8px;
}
.line {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
}
.line span {
  flex: 1;
  overflow-wrap: anywhere;
}
.line i {
  width: 9px;
  height: 9px;
  border-radius: 50%;
}
@media (prefers-reduced-motion: reduce) {
  .track span {
    transition: none;
  }
}
</style>

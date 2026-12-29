<script setup>
import { computed } from 'vue'
const props = defineProps({ review: { type: Object, required: true } })
const grades = {
  book: ['Без выбора', '#67788a'],
  dice: ['Случайный исход', '#66718f'],
  '!!': ['Блестящий ход', '#078e92'],
  '!': ['Сильный ход', '#347ccd'],
  '★': ['Лучший из проверенных', '#468840'],
  '✓': ['Хороший ход', '#548956'],
  '?!': ['Неточность', '#ad8119'],
  '?': ['Ошибка', '#c05e1f'],
  '??': ['Грубая ошибка', '#c23854'],
}
const grade = computed(() => grades[props.review.mark] ?? ['Нет оценки', '#67788a'])
const description = computed(() => {
  const r = props.review
  return [
    grade.value[0],
    r.checked ? 'Проверено вариантов: ' + r.checked : '',
    r.loss > 0 ? 'Потеря: ' + (r.loss * 100).toFixed(1) + ' п. п.' : '',
    r.best ? 'Альтернатива: ' + r.best : '',
  ]
    .filter(Boolean)
    .join(' · ')
})
</script>
<template>
  <span
    class="grade"
    tabindex="0"
    role="img"
    :aria-label="description"
    :title="description"
    :style="{ background: grade[1] }"
  >
    <svg
      v-if="review.mark === 'book'"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      stroke-width="1.6"
    >
      <path d="M10 6Q6 3 2 4V16Q6 15 10 18Q14 15 18 16V4Q14 3 10 6V18" />
    </svg>
    <svg v-else-if="review.mark === 'dice'" viewBox="0 0 20 20" fill="currentColor">
      <rect
        x="2"
        y="2"
        width="16"
        height="16"
        rx="3"
        stroke="currentColor"
        stroke-width="1.5"
        fill="none"
      />
      <circle cx="6" cy="6" r="1.6" />
      <circle cx="10" cy="10" r="1.6" />
      <circle cx="14" cy="14" r="1.6" />
    </svg>
    <template v-else>{{ review.mark }}</template>
  </span>
</template>
<style scoped>
.grade {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  vertical-align: middle;
  border-radius: 50%;
  width: 20px;
  height: 20px;
  flex: 0 0 20px;
  box-sizing: border-box;
  margin-right: 4px;
  color: #fff;
  font-size: 13px;
  font-weight: 800;
  cursor: help;
  line-height: 1;
}
svg {
  width: 15px;
  height: 15px;
}
</style>

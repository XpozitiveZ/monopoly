<script setup>
import { computed, ref } from 'vue'
import { money, buildCost } from '@/mocks/table'
const props = defineProps({ game: Object, room: Object, options: Object })
const settings = ref(false)
const sort = ref('assets')
const rows = computed(() =>
  props.game.players
    .map((p, id) => ({
      ...p,
      id,
      assets:
        p.balance +
        props.game.fields.reduce(
          (sum, f) =>
            f.owner === id
              ? sum + f.price * (f.mortgaged ? 0.5 : 1) + f.level * (f.buildCost ?? buildCost(f))
              : sum,
          0,
        ),
    }))
    .sort((a, b) => b[sort.value] - a[sort.value]),
)
</script>
<template>
  <section class="TableHelper" role="dialog" aria-label="Информация об игре" @click.stop>
    <div class="TableHelper-tabs">
      <div :class="{ _active: !settings }" @click="settings = false">Статистика</div>
      <div :class="{ _active: settings }" @click="settings = true">Настройки</div>
    </div>
    <div class="TableHelper-content">
      <div v-if="!settings">
        <div class="_matchtitle">
          <div class="_icon" :class="'_game_submode_' + (room?.submode ?? 0)"></div>
          <div class="_title">{{ room?.title || 'Обычная игра' }}</div>
        </div>
        <div class="TableHelper-content-stat">
          <div class="_time">
            <div>
              {{ Math.floor(game.elapsed / 60) }}:{{ String(game.elapsed % 60).padStart(2, '0') }}
            </div>
            <div>время игры</div>
          </div>
          <div class="_round">
            <div>{{ game.round }}</div>
            <div>раунд</div>
          </div>
          <div class="_roundtax _mod_0">
            <div>2,000k</div>
            <div></div>
          </div>
        </div>
        <div class="TableHelper-content-players">
          <div class="TableHelper-content-players-head">
            <div></div>
            <div class="_sortable" :class="{ _active: sort === 'assets' }" @click="sort = 'assets'">
              Активы
            </div>
            <div class="_sortable" :class="{ _active: sort === 'score' }" @click="sort = 'score'">
              Счёт
            </div>
          </div>
          <div v-for="p in rows" :key="p.id" class="TableHelper-content-players-row">
            <div>
              <div class="_dot" :class="'_index_' + p.id"></div>
              <div
                class="_avatar"
                :style="p.avatar ? { backgroundImage: 'url(' + p.avatar + ')' } : {}"
              >
                <i v-if="!p.avatar" class="ion-person"></i>
              </div>
              <div class="_nick">{{ p.name }}</div>
            </div>
            <div>{{ money(p.assets) }}</div>
            <div>{{ money(p.score) }}</div>
          </div>
        </div>
        <div v-if="game.viewers" class="TableHelper-content-viewers">
          Зрители: <span>{{ game.viewers.length }}</span>
          <div class="viewer-names">{{ game.viewers.join(' · ') }}</div>
        </div>
      </div>
      <div v-else class="TableHelper-content-options">
        <label
          >Звуки игры<select
            :value="options.sound"
            @change="$emit('option', 'sound', $event.target.value)"
          >
            <option>Громкие</option>
            <option>Тихие</option>
            <option>Выключены</option>
          </select></label
        >
        <label
          v-for="(label, key) in { spectators: 'Сообщения от зрителей', calm: 'Спокойные цвета' }"
          :key="key"
          ><input
            type="checkbox"
            :checked="options[key]"
            @change="$emit('option', key, $event.target.checked)"
          />{{ label }}</label
        >
      </div>
    </div>
  </section>
</template>
<style scoped src="@/assets/css/table-helper.css"></style>
<style scoped>
.viewer-names {
  margin: 6px 20px;
  overflow-wrap: anywhere;
  color: var(--color-font-2);
}
.TableHelper {
  top: 162.625px;
  left: 137.975px;
  width: 419.05px;
  height: 369.75px;
  border-radius: 5px;
}
.TableHelper-content {
  overflow: auto;
}
._avatar {
  display: grid;
  place-items: center;
  background-color: #ccc;
  font-size: 17px;
}
label {
  display: block;
  margin-bottom: 10px;
}
select {
  display: block;
  width: 100%;
  margin-top: 5px;
}
input[type='checkbox'] {
  appearance: none;
  display: inline-block;
  vertical-align: middle;
  cursor: pointer;
  background: #ddd;
  border: 0;
  border-radius: 5px;
  width: 50px;
  height: 25px;
  padding: 3px;
  margin: 0 10px 0 0;
}
input:checked {
  background: #8cc152;
}
input:before {
  content: '';
  display: block;
  background: white;
  width: 19px;
  height: 19px;
  border-radius: 4px;
}
input:checked:before {
  margin-left: auto;
}
</style>

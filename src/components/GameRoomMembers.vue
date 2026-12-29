<script setup>
import { botName, botIcon } from '@/botModels'
import BotPicker from './BotPicker.vue'
defineEmits(['join', 'addBot', 'removeBot'])
defineProps({
  players: { type: Array, required: true },
  own: Boolean,
  editable: Boolean,
  busy: Boolean,
})
</script>

<template>
  <div class="VueGamesRoomsOne-body-members" :class="{ 'room-members-own': own }">
    <template v-for="(player, index) in players" :key="index">
      <div v-if="player.slot === 'vs'" class="VueGamesRoomsOne-body-members-one _slot_vs">
        <svg class="VueGamesRoomsOne-vs-icon" viewBox="0 0 30 30" role="img" aria-label="2 на 2">
          <use href="#game-modifier-vs" />
        </svg>
      </div>
      <div v-else-if="player.botId" class="VueGamesRoomsOne-body-members-one _slot_user">
        <div class="VueGamesRoomsOne-body-members-one-avatar bot-avatar">
          <img :src="botIcon(player.botModel)" :title="botName(player.botModel)" alt="" />
          <button
            v-if="editable"
            type="button"
            class="remove-bot"
            :disabled="busy"
            :aria-label="'Убрать: ' + player.nick"
            @click="$emit('removeBot', player.botId)"
          >
            ×
          </button>
        </div>
        <div class="VueGamesRoomsOne-body-members-one-nick">{{ player.nick }}</div>
        <div v-if="player.botModel !== 'local/go'" class="model-name">
          {{ botName(player.botModel) }}
        </div>
      </div>
      <div v-else-if="editable && player.slot === 'join'" class="VueGamesRoomsOne-body-members-one">
        <BotPicker
          :busy="busy"
          :seat="players.slice(0, index).filter((p) => p.slot !== 'vs').length"
          @add="$emit('addBot', $event)"
        />
      </div>
      <div
        v-else
        :role="!own && player.slot === 'join' ? 'button' : undefined"
        :tabindex="!own && player.slot === 'join' ? 0 : undefined"
        @click="
          !own &&
          player.slot === 'join' &&
          $emit('join', players.slice(0, index).filter((p) => p.slot !== 'vs').length)
        "
        @keydown.enter="$event.currentTarget.click()"
        class="VueGamesRoomsOne-body-members-one"
        :class="player.slot ? `_slot_${player.slot}` : '_slot_user'"
      >
        <div
          class="VueGamesRoomsOne-body-members-one-avatar"
          :class="{ '_slot_join-avatar': player.slot === 'join' }"
          :style="
            player.avatar && !player.slot
              ? { backgroundImage: `url('${player.avatar}')` }
              : undefined
          "
        >
          <RouterLink
            v-if="!player.slot"
            :to="{ name: 'profile', params: { username: player.nick } }"
            :aria-label="player.nick"
          />
          <div v-if="player.online" class="_online"></div>
        </div>
        <div class="VueGamesRoomsOne-body-members-one-nick">
          <RouterLink
            v-if="!player.slot"
            :to="{ name: 'profile', params: { username: player.nick } }"
          >
            {{ player.nick }}
          </RouterLink>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.model-name {
  font-size: 11px;
  text-align: center;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-font-2);
}
.bot-avatar img {
  width: 100%;
  height: 100%;
  border-radius: 50%;
}
.remove-bot {
  position: absolute;
  right: -2px;
  top: -2px;
  width: 25px;
  height: 25px;
  padding: 0;
  border: 2px solid var(--color-block-bg);
  border-radius: 50%;
  background: #da4553;
  color: white;
  cursor: pointer;
  font: 20px/1 sans-serif;
}
.room-members-own ._slot_join .VueGamesRoomsOne-body-members-one-avatar::before {
  content: '•••';
  font-size: 34px;
  letter-spacing: 3px;
  line-height: 1;
}
.room-members-own ._slot_join .VueGamesRoomsOne-body-members-one-nick::before {
  content: 'ожидание';
}
</style>

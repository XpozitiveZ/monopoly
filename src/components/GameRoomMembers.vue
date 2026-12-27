<script setup>
defineEmits(['join'])
defineProps({
  players: { type: Array, required: true },
  own: Boolean,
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

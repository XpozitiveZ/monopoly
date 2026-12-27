<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import '@/assets/css/main.css'
import '@/assets/css/index.css'
import '@/assets/css/games.css'
import '@/assets/css/games-page.css'
import '@/assets/css/games-newroom.css'
import '@/assets/css/friends.css'
import '@/assets/css/design.css'
import '@/assets/css/profile.css'
import '@/assets/css/profile-archive.css'
import '@/assets/css/settings-archive.css'
import '@/assets/css/settings-profile-archive.css'
import '@/assets/css/settings-social-archive.css'
import '@/assets/css/settings-security-archive.css'
import '@/assets/css/ionicons.min.css'
import '@/assets/css/scrollable.min.css'
import '@/assets/css/app-overrides.css'
import HeaderComponent from '@/components/HeaderComponent.vue'
import SiteFooter from '@/components/SiteFooter.vue'

import { alerts } from '@/stores/inbox'
const activeGame = computed(() => alerts.value.find((a) => a.kind === 'game'))
const route = useRoute()
const isHome = computed(() => route.name === 'home')
</script>

<template>
  <div class="site-shell" :class="{ 'site-shell-home': isHome }">
    <HeaderComponent />
    <RouterLink
      v-if="activeGame"
      class="resume-game"
      :to="{ name: 'game', params: { roomId: activeGame.roomId } }"
      >Присоединиться к игре <span aria-hidden="true">→</span></RouterLink
    >
    <main><RouterView /></main>
    <SiteFooter />
  </div>
</template>

<style scoped>
a.resume-game {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  position: relative;
  z-index: 5;
  min-height: 54px;
  color: #fff;
  background: #df4856;
  text-decoration: none;
  border: 0;
  font-size: 19px;
  font-weight: 600;
  transition: background 0.16s;
}
a.resume-game:hover {
  background: #ca3544;
}
.resume-game span {
  font-size: 26px;
}
.site-shell-home:has(.resume-game) {
  background: #37bc9d;
}
</style>

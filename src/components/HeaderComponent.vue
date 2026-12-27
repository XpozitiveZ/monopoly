<script setup>
import { computed, ref, watch } from 'vue'
import { apiBase } from '@/mocks/api'
import { alerts, conversations, refreshAlerts, refreshInbox } from '@/stores/inbox'
import PlayerSearch from './PlayerSearch.vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { auth, signOut } from '@/stores/auth'

const route = useRoute()
const router = useRouter()
function findPlayer(username) {
  router.push({ name: 'profile', params: { username } })
}
const profileMenuOpen = ref(false)
let closeMenuTimer

function openProfileMenu() {
  clearTimeout(closeMenuTimer)
  profileMenuOpen.value = true
}

function scheduleProfileMenuClose() {
  clearTimeout(closeMenuTimer)
  closeMenuTimer = setTimeout(() => {
    profileMenuOpen.value = false
  }, 150)
}
const isHome = computed(() => route.name === 'home')
const links = [{ label: 'Друзья', to: '/friends', name: 'friends', auth: true }]
const visibleLinks = computed(() => links.filter((link) => !link.auth || auth.user))

const profilePath = computed(() => ({ name: 'profile', params: { username: auth.user?.nick } }))
const friendRequests = computed(() => alerts.value.filter((a) => a.kind === 'friend').length)
const unread = computed(() =>
  alerts.value.reduce((sum, a) => sum + (a.kind === 'message' ? a.count : 0), 0),
)
watch(
  () => auth.user?.id,
  (id, _, cleanup) => {
    if (!apiBase) return
    conversations.value = []
    alerts.value = []
    if (!id) return
    const update = () => {
      if (document.hidden) return
      refreshAlerts().catch(() => {})
      if (route.name === 'messages') refreshInbox().catch(() => {})
    }
    update()
    const timer = setInterval(update, 10000)
    document.addEventListener('visibilitychange', update)
    cleanup(() => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', update)
    })
  },
  { immediate: true },
)

watch(
  () => route.name,
  (name) => {
    if (name === 'messages' && apiBase && auth.user) refreshInbox().catch(() => {})
  },
)

async function logout() {
  profileMenuOpen.value = false
  await signOut()
  router.push('/')
}
</script>

<template>
  <div
    class="block header"
    :class="{ 'header-home': isHome }"
    :mnpl-style="isHome ? 'transparent-white' : null"
  >
    <div class="widther">
      <RouterLink to="/" class="header-logo" aria-label="Monopoly One — главная">
        <svg viewBox="0 0 500 500" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
          <path
            d="M111.02 54.95c4.73-13.92 9.11-27.95 14.08-41.78 3.08 1.26 3.81 4.76 5.31 7.4 38.74 77.58 77.54 155.14 116.27 232.73.86 1.78 2.05 3.36 3.32 4.87 2.01-2.22 3.41-4.88 4.68-7.57 37.95-76 75.92-151.99 113.91-227.98 1.71-3.22 2.92-6.79 5.43-9.51 1.39 1.11 1.97 2.82 2.53 4.44 34.23 103.05 68.61 206.05 102.93 309.07 5.05 16.14 10.48 32.16 15.84 48.2 1.01 2.98 2.25 5.88 3.52 8.75-19.49 9.8-38.37 20.78-56.62 32.72-15.73 10.23-30.62 21.73-44.4 34.46-1.24-1.39-2.24-2.98-2.56-4.83-11.77-46.96-23.67-93.89-35.48-140.85-2.07-7.48-3.4-15.19-6.05-22.5-1.04.95-2.09 1.93-2.7 3.23-31.46 62.95-62.9 125.93-94.38 188.88-1.91 3.59-3.35 7.48-5.76 10.78-2.15.77-2.79-1.58-3.66-2.99-31.75-63.53-63.47-127.07-95.23-190.6-1.57-3.01-2.78-6.27-4.94-8.93-1.64.51-1.77 2.38-2.24 3.76-12.92 51.67-26.07 103.28-39 154.95-.85 3.15-1.23 6.67-3.63 9.12-25.28-23.66-54.86-42.1-85-58.87-5.29-3.06-11.04-5.28-16.1-8.74 8.9-25.05 16.84-50.44 25.44-75.61 7.67-20.98 14.28-42.32 21.49-63.46 21-63.05 42.05-126.08 63-189.14z"
          />
        </svg>
        <div>Monopoly One</div>
      </RouterLink>

      <div class="header-findgame">
        <RouterLink to="/games" class="button button-grass">Поиск игр</RouterLink>
      </div>
      <nav class="header-menu" aria-label="Основная навигация">
        <RouterLink
          v-for="link in visibleLinks"
          :key="link.name"
          :to="link.to"
          class="header-menu-one"
          :aria-label="friendRequests ? link.label + ' · Заявки: ' + friendRequests : link.label"
        >
          <span class="link-name">{{ link.label }}</span>
          <svg
            class="friends-icon"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            aria-hidden="true"
          >
            <circle cx="9" cy="8" r="3.5" />
            <path d="M2 20v-1a7 6 0 0 1 14 0v1M16 5a3 3 0 0 1 0 6m2 3q4 1 4 6" />
          </svg>
          <span v-if="friendRequests" class="unread">{{ friendRequests }}</span>
        </RouterLink>
      </nav>

      <div v-if="!auth.user" class="header-auth">
        <RouterLink to="/auth" class="button button-grass">Войти</RouterLink>
      </div>

      <template v-if="auth.user">
        <div class="header-right">
          <PlayerSearch compact label="Ник игрока" @search="findPlayer" />
          <div
            class="header-right-one _im"
            role="button"
            tabindex="0"
            aria-label="Сообщения"
            title="Сообщения"
            @click="router.push('/messages')"
            @keydown.enter="router.push('/messages')"
          >
            <span class="unread" v-if="unread">{{ unread }}</span>
          </div>
        </div>

        <div
          class="HeaderUser"
          :class="{ _opened: profileMenuOpen }"
          @mouseenter="openProfileMenu"
          @mouseleave="scheduleProfileMenuClose"
        >
          <button
            class="HeaderUser-avatar"
            :style="auth.user.avatar ? { backgroundImage: 'url(' + auth.user.avatar + ')' } : {}"
            type="button"
            aria-label="Меню профиля"
            :aria-expanded="profileMenuOpen"
          ></button>
          <div class="HeaderUser-menu">
            <RouterLink
              :to="profilePath"
              class="HeaderUser-menu-user"
              @click="profileMenuOpen = false"
            >
              <div class="HeaderUser-menu-user-info">
                <div class="HeaderUser-menu-user-info-nick">{{ auth.user.nick }}</div>
              </div>
            </RouterLink>
            <div class="HeaderUser-menu-separator"></div>
            <RouterLink to="/settings" class="HeaderUser-menu-one" @click="profileMenuOpen = false"
              >Настройки</RouterLink
            >
            <div class="HeaderUser-menu-separator"></div>
            <div
              class="HeaderUser-menu-one"
              role="button"
              tabindex="0"
              @click="logout"
              @keydown.enter="logout"
            >
              Выйти
            </div>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.header-right-one._im {
  position: relative;
}
.unread {
  position: absolute;
  right: -5px;
  top: 3px;
  background: #ed5564;
  color: white;
  font-size: 11px;
  border-radius: 9px;
  min-width: 17px;
  text-align: center;
  line-height: 17px;
}
/* The archive uses a 1000px centered navigation row inside a 75px overlay header. */
.header {
  min-width: 0;
}
.header > .widther {
  width: min(100% - 32px, 1000px) !important;
  height: 75px;
}
.header-logo {
  flex: 0 0 auto;
  margin-right: 25px !important;
}
.header-logo > svg {
  width: 30px !important;
  height: 30px !important;
}
.header-findgame {
  flex: 0 0 auto;
  margin-right: 10px !important;
}
.header-auth {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  height: 100%;
  margin-left: 10px;
}
.header-auth .button {
  white-space: nowrap;
}
.header-menu {
  flex: 1 1 auto;
  justify-content: flex-start;
  min-width: 0;
}
.friends-icon {
  display: none;
  width: 23px;
}
.header-menu .header-menu-one .unread {
  top: 0;
  right: 0;
}
.header-menu .header-menu-one {
  position: relative;
  flex: 0 0 auto;
  margin: 17px 0 !important;
  padding: 0 15px !important;
  white-space: nowrap;
}
.header:not(.header-home) .header:not(.header-home) .header-right > div::before {
  color: var(--color-font-2) !important;
}
.header-right {
  flex: 0 0 auto;
  margin: 0 20px !important;
}
.HeaderUser {
  flex: 0 0 auto;
  position: relative;
  display: block;
  margin: 17px 0;
  border-radius: 100%;
  width: 40px;
  height: 40px;
  z-index: 2;
}
.HeaderUser-avatar {
  position: absolute;
  top: 0;
  right: 0;
  border: 0;
  border-radius: 99999px;
  width: 40px;
  height: 40px;
  background: url('/src/assets/images/default_avatar.png') center/cover;
  pointer-events: none;
  transition: right 0.15s;
}
.HeaderUser-menu {
  position: absolute;
  top: -10px;
  right: -10px;
  z-index: -1;
  border-radius: 5px;
  padding-bottom: 7px;
  width: 225px;
  opacity: 1;
  transition: opacity 0.15s;
  background: var(--color-block-bg);
  box-shadow: 0 0 20px rgba(0, 0, 0, 0.2);
}
.HeaderUser-menu-user,
.HeaderUser-menu-one {
  display: block;
  border: 0 !important;
  padding: 7px 15px;
  color: var(--color-font) !important;
  cursor: pointer;
}
.HeaderUser-menu-user {
  margin-bottom: -7px;
  padding: 10px 15px;
  overflow: hidden;
}
.HeaderUser-menu-user-info {
  margin-left: 50px;
}
.HeaderUser-menu-user-info-nick {
  height: 40px;
  font-size: 15px;
  line-height: 40px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.HeaderUser-menu-one:hover {
  background: rgba(140, 193, 82, 0.75);
  color: #fff !important;
}
.HeaderUser-menu-separator {
  margin: 7px 0;
  height: 1px;
  background: var(--color-border-1);
}
.HeaderUser:not(._opened) .HeaderUser-menu {
  opacity: 0;
  visibility: hidden;
  pointer-events: none;
}
.HeaderUser._opened .HeaderUser-avatar {
  right: 160px;
}
@media (max-width: 1000px) {
  .header > .widther {
    width: min(100% - 32px, 1000px) !important;
  }
  .header-logo {
    margin-right: 12px !important;
  }
  .header-logo > div {
    display: none;
  }
  .header-findgame {
    margin-right: 4px !important;
  }
  .header-findgame .button {
    padding: 0 10px;
  }
  .header-menu .header-menu-one {
    padding: 0 9px !important;
  }
  .header-right {
    margin: 0 10px !important;
  }
  .header-right > div {
    width: 34px !important;
    margin-right: 2px !important;
  }
}
@media (max-width: 720px) {
  .header-menu {
    display: flex !important;
    justify-content: flex-end;
  }
  .header-menu .link-name {
    display: none;
  }
  .header-menu .friends-icon {
    display: block;
  }
  .header-menu .header-menu-one {
    height: 40px;
    padding: 0 6px !important;
  }
  .header-menu .header-menu-one .unread {
    right: -2px;
    top: -2px;
  }
  .header-right {
    margin-right: 5px !important;
  }
  .header-right {
    margin-left: auto !important;
  }
}
@media (max-width: 400px) {
  .header-findgame .button {
    padding: 0 8px;
    font-size: 12px;
  }
  .header-right {
    margin-right: 8px !important;
  }
}
</style>

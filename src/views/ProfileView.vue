<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import defaultAvatar from '@/assets/images/default_avatar.png'
import { auth } from '@/stores/auth'
import MatchHistory from '@/components/MatchHistory.vue'
import { apiBase, getProfile, respondToRequest, request } from '@/mocks/api'

const route = useRoute()
const profile = ref(null)
const otherPlayer = computed(
  () => apiBase && auth.user && profile.value?.id && auth.user.id !== profile.value.id,
)
const loading = ref(true)
const busy = ref(false)
const error = ref('')
async function changeFriendship() {
  const current = profile.value
  busy.value = true
  error.value = ''
  try {
    if (current.relation === 'outgoing') await respondToRequest(current.nick, 'outgoing')
    else if (current.relation === 'incoming') await respondToRequest(current.nick, 'incoming', true)
    else await request('/friends/' + encodeURIComponent(current.nick), {})
    const updated = await getProfile(current.nick)
    if (profile.value === current) profile.value = updated
  } catch (cause) {
    if (profile.value === current) error.value = cause.message
  } finally {
    busy.value = false
  }
}

watch(
  () => {
    const username = route.params.username
    return username || auth.user?.nick
  },
  async (nick, _previous, onCleanup) => {
    let stale = false
    onCleanup(() => {
      stale = true
    })
    loading.value = true
    error.value = ''
    profile.value = null
    try {
      const result = nick ? await getProfile(nick) : null
      if (!stale) profile.value = result
    } finally {
      if (!stale) loading.value = false
    }
  },
  { immediate: true },
)
</script>

<template>
  <div v-if="profile" class="profile" :class="{ _nocover: !profile.cover }">
    <div class="profile-top">
      <div class="profile-top-cover">
        <div
          class="_img"
          :style="profile.cover ? { backgroundImage: 'url(' + profile.cover + ')' } : {}"
        ></div>
        <div class="_fade"></div>
      </div>
      <div class="profile-top-info">
        <div class="profile-top-info-avatar" :class="{ _online: profile.online }">
          <div
            class="profile-top-info-avatar-image"
            :style="{ backgroundImage: `url('${profile.avatar || defaultAvatar}')` }"
          ></div>
        </div>
        <div class="profile-top-info-main">
          <h1 class="profile-top-info-main-nick">
            <span class="_nick">{{ profile.nick }}</span>
            <RouterLink
              v-if="otherPlayer"
              class="message-player"
              :to="{ name: 'messages', params: { nick: profile.nick } }"
              :aria-label="'Написать ' + profile.nick"
              :title="'Написать ' + profile.nick"
            />
          </h1>
          <div v-if="profile.rating != null" class="profile-rating">
            <svg
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.8"
              aria-hidden="true"
            >
              <path d="M5 8 12 3l7 5v8l-7 5-7-5z" />
              <path d="m8 14 4-4 4 4" /></svg
            >Рейтинг <strong>{{ profile.rating }}</strong>
          </div>
          <div v-if="otherPlayer" class="friend-action">
            <span v-if="profile.relation === 'friends'">У вас в друзьях</span>
            <button
              v-else
              type="button"
              class="btn btn-ok"
              :disabled="busy"
              @click="changeFriendship"
            >
              {{
                profile.relation === 'incoming'
                  ? 'Принять заявку'
                  : profile.relation === 'outgoing'
                    ? 'Отменить заявку'
                    : 'Добавить в друзья'
              }}
            </button>
            <span v-if="error" role="alert">{{ error }}</span>
          </div>
          <div class="profile-top-stat-list">
            <div class="profile-top-stat-list-one">
              <div class="_val">{{ profile.matches }}</div>
              <div class="_key">Матчи</div>
            </div>
            <div class="profile-top-stat-list-one">
              <div class="_val">{{ profile.wins }}</div>
              <div class="_key">Победы</div>
            </div>

            <div class="profile-top-stat-list-one _friends">
              <RouterLink
                class="_friends-stat"
                :to="{ name: 'profile-friends', params: { username: profile.nick } }"
              >
                <div class="_val">{{ profile.friends.length }}</div>
                <div class="_key">Друзья</div>
              </RouterLink>
              <div v-if="profile.friends.length" class="_friends-list">
                <RouterLink
                  v-for="friend in profile.friends.slice(0, 5)"
                  :key="friend.nick"
                  :to="{ name: 'profile', params: { username: friend.nick } }"
                  :aria-label="friend.nick"
                  :title="friend.nick"
                  :style="{ backgroundImage: `url('${friend.avatar || defaultAvatar}')` }"
                />
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
    <MatchHistory v-if="apiBase && auth.user && profile.id" :key="profile.id" :profile="profile" />
  </div>
  <div v-else class="widther">
    <p class="block" role="status">
      {{ loading ? 'Загрузка профиля…' : 'Пользователь не найден.' }}
    </p>
  </div>
</template>

<style scoped>
.friend-action {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 8px 0 16px;
}
.profile-top-info-main-nick {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 0;
  overflow-wrap: anywhere;
}
.profile-top-info-main-nick a.message-player {
  display: grid;
  place-items: center;
  flex: 0 0 38px;
  height: 38px;
  border: 0 !important;
  border-radius: 50%;
  color: inherit;
  background: #ffffff24;
  transition:
    background-color 0.15s,
    color 0.15s;
}
.message-player::before {
  content: '\f11c';
  font: 26px/1 Ionicons;
}
._nocover .profile-top-info-main-nick a.message-player {
  background: #3bafda1a;
  color: #3bafda;
}
.profile .profile-top-info-main-nick a.message-player:is(:hover, :focus-visible) {
  background: #3bafda;
  color: white;
}
.profile-top-info-avatar-image {
  background-position: center;
  background-size: cover;
}
.profile-top-stat-list {
  margin: 12px 0 0;
  width: auto;
  height: auto;
  flex-wrap: wrap;
  gap: 12px 20px;
}
.profile-top-stat-list-one:not(:first-child) {
  margin-left: 0;
}
.profile-top-stat-list-one._friends {
  align-items: center;
  flex-wrap: wrap;
}
.profile-rating {
  display: flex;
  align-items: center;
  gap: 7px;
  margin: 9px 0 24px;
  font-size: 17px;
}
.profile-rating svg {
  width: 29px;
  height: 29px;
  color: #ed9d48;
}
.profile-top-stat-list-one a._friends-stat {
  border-bottom: none !important;
  text-decoration: none;
  box-shadow: none;
  color: inherit;
}
.profile-top-stat-list-one._friends ._friends-list {
  margin-left: 8px;
  padding-top: 0;
}
@media (max-width: 760px) {
  .profile-top-info {
    width: min(100% - 40px, 1000px);
    height: auto;
    min-height: 160px;
    padding-bottom: 12px;
  }
  .profile-top-info-avatar {
    width: 120px;
    height: 120px;
  }
  .profile-top-info-main {
    min-width: 0;
  }
  .profile-top-stat-list-one ._val {
    font-size: 24px;
  }
  .profile-top-stat-list-one._friends ._friends-list > a {
    width: 30px;
    height: 30px;
  }
  .profile-top-info-main-nick ._nick {
    font-size: 30px;
  }
}
</style>

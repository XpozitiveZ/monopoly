<script setup>
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { request } from '@/mocks/api'
import { auth, initAuth, afterOAuth } from '@/stores/auth'
import { providers } from '@/assets/social/providers'

const route = useRoute()
const router = useRouter()
const profile = ref(null)
const accepted = ref(false)
const useEmail = ref(true)
const useAvatar = ref(true)
const error = ref('')
const busy = ref(false)

onMounted(async () => {
  const result = route.query.result
  if (result === 'success' && auth.user) return router.replace(afterOAuth())
  if (result !== 'signup' || auth.user) {
    error.value =
      result === 'cancelled' ? 'Вход отменён.' : 'Не удалось завершить вход. Попробуйте ещё раз.'
    return
  }
  try {
    profile.value = await request('/auth/oauth/signup')
  } catch (e) {
    error.value = e.message
  }
})

async function finish() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await request('/auth/oauth/signup', {
      nick: profile.value.nick,
      accepted: accepted.value,
      useAvatar: !!profile.value.avatar && useAvatar.value,
      useEmail: !!profile.value.email && useEmail.value,
    })
    await initAuth()
    await router.replace(afterOAuth())
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section class="widther signup">
    <div class="block">
      <h2 class="title title-3">{{ profile ? 'Завершение регистрации' : 'Вход через сервисы' }}</h2>
      <form v-if="profile" class="paragraph form2" @submit.prevent="finish">
        <p>
          Вход через {{ providers.find((p) => p.id === profile.provider)?.name }}. Почта и пароль не
          обязательны.
        </p>
        <div class="form2-row">
          <label class="form2-label" for="service-nick">Никнейм в игре</label>
          <input
            id="service-nick"
            type="text"
            v-model.trim="profile.nick"
            class="form-input"
            required
            minlength="2"
            maxlength="20"
            autocomplete="nickname"
          />
        </div>
        <label v-if="profile.avatar" class="choice">
          <input type="checkbox" v-model="useAvatar" />
          <img
            width="40"
            height="40"
            :src="'data:image/jpeg;base64,' + profile.avatar"
            alt=""
          />Использовать аватар
        </label>
        <label v-if="profile.email" class="choice"
          ><input type="checkbox" v-model="useEmail" /><span
            >Использовать почту {{ profile.email }}</span
          ></label
        >
        <label class="choice"
          ><input type="checkbox" v-model="accepted" required />
          <span
            >Принимаю
            <a href="https://monopoly-one.com/pages/rules" target="_blank" rel="noopener"
              >Правила сайта</a
            ></span
          >
        </label>
        <button class="btn btn-ok" :disabled="busy">Начать играть</button>
      </form>
      <p v-if="error" class="paragraph" role="alert">{{ error }}</p>
      <div class="paragraph"><RouterLink to="/auth">Вернуться ко входу</RouterLink></div>
    </div>
  </section>
</template>
<style scoped>
.signup form {
  margin: 0 20px 20px;
}
.signup form p {
  margin: 0 0 15px;
}
.signup {
  max-width: 420px;
}
.choice {
  display: flex;
  align-items: center;
  gap: 9px;
  margin: 15px 0;
  overflow-wrap: anywhere;
}
.choice input {
  flex: none;
  accent-color: #83b747;
}
img {
  border-radius: 50%;
  object-fit: cover;
}
[role='alert'] {
  color: var(--color-grapefruit);
}
</style>

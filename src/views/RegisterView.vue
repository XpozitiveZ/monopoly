<script setup>
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { signUp } from '@/stores/auth'

const router = useRouter()
const form = reactive({ email: '', password: '', passwordRetype: '', nick: '', accepted: false })
const error = ref('')
const busy = ref(false)

async function submit() {
  if (busy.value) return
  error.value = ''
  busy.value = true
  try {
    const user = await signUp({ ...form })
    await router.push({ name: 'profile', params: { username: user.nick } })
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="widther registration">
    <div class="block">
      <div class="title title-2">Регистрация</div>
      <form id="reg-form" class="form" @submit.prevent="submit">
        <div class="form-row">
          <label for="reg-email">Электронная почта</label>
          <input
            id="reg-email"
            v-model.trim="form.email"
            required
            autocomplete="email"
            autocapitalize="off"
            class="form-input"
            type="email"
            placeholder="например, ivan@mail.ru"
          />
        </div>
        <div class="form-row">
          <label for="reg-password">Пароль</label>
          <input
            id="reg-password"
            v-model="form.password"
            required
            autocomplete="new-password"
            minlength="4"
            maxlength="32"
            class="form-input"
            type="password"
            placeholder="От 4 до 32 символов"
          />
        </div>
        <div class="form-row">
          <label for="reg-passwordRetype">Повторите пароль</label>
          <input
            id="reg-passwordRetype"
            v-model="form.passwordRetype"
            required
            autocomplete="new-password"
            minlength="4"
            maxlength="32"
            class="form-input"
            type="password"
            placeholder="например, ••••••••••"
          />
        </div>
        <div class="form-row">
          <label for="reg-nick">Никнейм</label>
          <input
            id="reg-nick"
            v-model.trim="form.nick"
            required
            autocomplete="nickname"
            minlength="2"
            maxlength="20"
            class="form-input"
            type="text"
            placeholder="например, nagibator2005"
          />
        </div>
        <div class="form-row">
          <label class="consent">
            <input v-model="form.accepted" type="checkbox" required />
            <span
              >Я прочитал
              <a href="https://monopoly-one.com/pages/rules" target="_blank" rel="noopener"
                >Правила&nbsp;Сайта</a
              >
              и&nbsp;принимаю&nbsp;их.</span
            >
          </label>
        </div>
        <div v-if="error" class="form-row" role="alert" style="color: var(--color-grapefruit)">
          {{ error }}
        </div>
        <div class="form-row">
          <input
            class="button button-grass"
            type="submit"
            :value="busy ? 'Подождите...' : 'Зарегистрироваться'"
            :disabled="busy"
          />
        </div>
      </form>
    </div>
  </div>
</template>

<style scoped>
.registration {
  max-width: 360px;
}
#reg-form .consent {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  line-height: 1.45;
  cursor: pointer;
}
.consent input {
  flex: none;
  width: 16px;
  height: 16px;
  margin: 2px 0 0;
  accent-color: #8cbb50;
}
</style>

<script setup>
import { ref, reactive } from 'vue'
import { auth, initAuth } from '@/stores/auth'
import { apiBase, request } from '@/mocks/api'

const email = ref('')
const emailPassword = ref('')
const currentPassword = ref('')
const password = ref('')
const repeat = ref('')
const busy = ref(false)
const statuses = reactive({ email: '', password: '', sessions: '' })

async function submit(kind) {
  if (busy.value) return
  busy.value = true
  Object.assign(statuses, { email: '', password: '', sessions: '' })
  try {
    if (!apiBase) throw new Error('Настройки доступны в сетевой версии.')
    if (kind === 'sessions') {
      const { revoked } = await request('/account/sessions/revoke-others', {})
      statuses.sessions = revoked
        ? 'Другие сессии завершены. Вы остались в аккаунте.'
        : 'Нет других активных сессий.'
      return
    }
    const changeMail = kind === 'email'
    const payload = changeMail
      ? { email: email.value }
      : { password: password.value, passwordRetype: repeat.value }
    if (auth.user.hasPassword)
      payload.currentPassword = changeMail ? emailPassword.value : currentPassword.value
    await request('/account/security', payload)
    emailPassword.value = currentPassword.value = ''
    if (changeMail) email.value = ''
    else password.value = repeat.value = ''
    await initAuth()
    statuses[kind] = changeMail
      ? 'Почта сохранена. Другие сессии не затронуты.'
      : 'Пароль сохранён. Другие сессии завершены.'
  } catch (e) {
    statuses[kind] = e.message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section v-if="auth.user">
    <h2 class="title title-2 title-noblock">Безопасность</h2>
    <div class="block">
      <h3 class="title title-3">Электронная почта</h3>
      <form class="paragraph form2" @submit.prevent="submit('email')">
        <p>
          {{
            auth.user.email
              ? 'Текущая почта: ' + auth.user.email
              : 'Почта не указана. Для входа через сервис она не нужна.'
          }}
        </p>
        <div class="form2-row">
          <label for="account-email" class="form2-label">{{
            auth.user.email ? 'Новая почта' : 'Электронная почта'
          }}</label>
          <input
            id="account-email"
            class="form-input"
            v-model.trim="email"
            type="email"
            required
            autocomplete="email"
          />
        </div>
        <div class="form2-row" v-if="auth.user.hasPassword">
          <label class="form2-label" for="email-current-password">Текущий пароль</label>
          <input
            id="email-current-password"
            class="form-input"
            v-model="emailPassword"
            type="password"
            required
            autocomplete="current-password"
          />
        </div>
        <p role="status" v-if="statuses.email">{{ statuses.email }}</p>
        <button class="btn btn-ok" :disabled="busy">Сохранить почту</button>
      </form>
    </div>
    <div class="block" v-if="auth.user.email">
      <h3 class="title title-3">
        {{ auth.user.hasPassword ? 'Смена пароля' : 'Создание пароля' }}
      </h3>
      <form class="paragraph form2" @submit.prevent="submit('password')">
        <p v-if="!auth.user.hasPassword">
          Пароль нужен только для входа по почте. Через привязанный сервис можно войти без него.
        </p>
        <input type="hidden" autocomplete="username" :value="auth.user.email" />
        <div class="form2-row" v-if="auth.user.hasPassword">
          <label class="form2-label" for="settings-current-password">Текущий пароль</label>
          <input
            class="form-input"
            id="settings-current-password"
            v-model="currentPassword"
            type="password"
            required
            autocomplete="current-password"
          />
        </div>
        <div class="form2-row">
          <label class="form2-label" for="settings-new-password">Новый пароль</label>
          <input
            id="settings-new-password"
            class="form-input"
            v-model="password"
            type="password"
            required
            autocomplete="new-password"
            minlength="4"
            maxlength="32"
          />
        </div>
        <div class="form2-row">
          <label class="form2-label" for="settings-repeat-password">Повторите пароль</label>
          <input
            id="settings-repeat-password"
            class="form-input"
            v-model="repeat"
            type="password"
            required
            autocomplete="new-password"
            minlength="4"
            maxlength="32"
          />
        </div>
        <p>После сохранения пароля будут завершены все сессии, кроме текущей.</p>
        <p role="status" v-if="statuses.password">{{ statuses.password }}</p>
        <button class="btn btn-ok" :disabled="busy">Сохранить пароль</button>
      </form>
    </div>
    <div class="block">
      <h3 class="title title-3">Сессии</h3>
      <div class="paragraph">
        <p>
          Выйдите из аккаунта на других устройствах и в других браузерах. Текущая сессия останется
          активной.
        </p>
        <p role="status" v-if="statuses.sessions">{{ statuses.sessions }}</p>
        <button type="button" class="btn btn-error" :disabled="busy" @click="submit('sessions')">
          Завершить другие сессии
        </button>
      </div>
    </div>
  </section>
</template>
<style scoped>
form.form2 {
  padding: 0 20px 20px;
}
form .form2-row {
  margin-bottom: 14px;
}
.form-input {
  max-width: 410px;
  display: block;
}
p {
  margin: 0 0 15px;
  overflow-wrap: anywhere;
}
[role='status'] {
  font-weight: 600;
}
.btn {
  max-width: 100%;
  height: auto;
  min-height: 35px;
  white-space: normal;
}
</style>

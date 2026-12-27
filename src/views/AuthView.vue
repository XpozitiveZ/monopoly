<script setup>
import { providers } from '@/assets/social/providers'
import { ref } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import { apiBase } from '@/mocks/api'
import { signIn, beginOAuth } from '@/stores/auth'

const route = useRoute()
const router = useRouter()
const email = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)
const fields = { nick: 'Никнейм', avatar: 'Аватар', email: 'Почту' }
const imports = ref({ nick: true, avatar: true, email: true })
const serviceError = ref('')
async function loginWith(provider) {
  if (busy.value) return
  busy.value = true
  serviceError.value = ''
  try {
    await beginOAuth(provider.id, imports.value, destination())
  } catch (e) {
    serviceError.value = e.message
    busy.value = false
  }
}

function destination() {
  const next = route.query.next
  return typeof next === 'string' && /^\/(?![/\\])/.test(next) && !next.includes('\\')
    ? next
    : '/games'
}

async function submit() {
  await login(email.value, password.value)
}

async function login(email, password) {
  if (busy.value) return
  error.value = ''
  busy.value = true
  try {
    await signIn({ email, password })
    await router.push(destination())
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="widther auth">
    <div class="block">
      <div class="auth-side">
        <div class="title title-3">Авторизация</div>
        <p>Авторизуйтесь при помощи логина и пароля от вашего аккаунта на Monopoly&nbsp;One.</p>
        <div class="paragraph">
          <form id="auth-form" class="form2" @submit.prevent="submit">
            <div class="form2-row">
              <label class="form2-label" for="auth-form-email">Электронная почта</label>
              <input
                id="auth-form-email"
                v-model.trim="email"
                autocomplete="username"
                required
                class="form-input"
                type="email"
                autocapitalize="off"
                placeholder="например, ivan@example.com"
              />
            </div>
            <div class="form2-row">
              <label class="form2-label" for="auth-form-password">Пароль</label>
              <input
                id="auth-form-password"
                v-model="password"
                autocomplete="current-password"
                required
                class="form-input"
                type="password"
                placeholder="например, ••••••••••"
              />
            </div>
            <div v-if="error" class="form2-row" role="alert" style="color: var(--color-grapefruit)">
              {{ error }}
            </div>
            <div class="form2-row">
              <input
                class="btn btn-ok"
                type="submit"
                :value="busy ? 'Вход...' : 'Войти'"
                :disabled="busy"
              />
              <RouterLink to="/restore" style="margin-left: 15px">Забыли пароль?</RouterLink>
            </div>
          </form>
        </div>
      </div>
      <div class="auth-separator"></div>
      <div class="auth-side">
        <div class="title title-3">Вход через сервисы</div>
        <fieldset class="imports">
          <legend>Импортировать следующее:</legend>
          <div class="choices">
            <label v-for="(label, key) in fields" :key="key">
              <input v-model="imports[key]" type="checkbox" :name="key" />{{ label }}
            </label>
          </div>
        </fieldset>
        <div class="providers">
          <button
            v-for="provider in providers"
            :key="provider.name"
            type="button"
            class="provider"
            :style="{ '--brand': provider.color }"
            :disabled="busy"
            @click="loginWith(provider)"
          >
            <img :src="provider.icon" width="23" height="23" alt="" />{{ provider.name }}
          </button>
        </div>
        <div class="service-info" role="status">
          <template v-if="serviceError">
            {{ serviceError }}
            <button
              v-if="!apiBase"
              class="btn btn-ok"
              type="button"
              @click="login('demo@example.com', 'demo1234')"
            >
              Продолжить в демо
            </button>
          </template>
          <template v-else
            >При первом входе можно перенести только те данные, которые предоставляет
            сервис.</template
          >
        </div>
      </div>
    </div>
    <div class="auth-more">
      Зарегистрироваться без помощи социальной сети можно <RouterLink to="/reg">здесь</RouterLink>.
    </div>
  </div>
</template>
<style scoped>
.auth > .block {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 50px;
}
.auth > .block::after {
  display: none;
}
.auth .auth-side {
  width: auto;
  min-width: 0;
}
.auth .auth-separator {
  top: 0;
}
.imports {
  border: 0;
  margin: 0 20px 19px;
  padding: 0;
  min-width: 0;
}
.imports legend {
  padding: 0;
  margin-bottom: 12px;
}
.choices {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 8px;
}
.choices label {
  display: flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
  font-size: 14px;
}
.choices input {
  margin: 0;
  width: 16px;
  height: 16px;
  accent-color: #83b747;
  cursor: pointer;
}
.providers {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  margin: 0 20px;
}
.provider {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 9px;
  height: 44px;
  border: 1px solid color-mix(in srgb, var(--brand) 24%, transparent);
  border-radius: 7px;
  background: color-mix(in srgb, var(--brand) 7%, var(--color-block-bg));
  color: var(--color-font);
  font: inherit;
  font-size: 15px;
  font-weight: 600;
  cursor: pointer;
  transition:
    background-color 0.15s,
    border-color 0.15s;
}
.provider:hover,
.provider:focus-visible {
  background: color-mix(in srgb, var(--brand) 15%, var(--color-block-bg));
  border-color: var(--brand);
}
.provider:last-child {
  grid-column: 1/-1;
}
.provider img {
  object-fit: contain;
}
.service-info {
  margin: 15px 20px 20px;
  color: var(--color-font-2);
  font-size: 13px;
  line-height: 1.45;
}
@media (max-width: 740px) {
  .auth.widther {
    max-width: 410px;
  }
  .auth > .block {
    grid-template-columns: 1fr;
    gap: 0;
  }
  .auth .auth-separator {
    position: static;
    width: auto;
    height: 0;
    border: 0;
    border-top: 1px solid var(--color-border-1);
  }
  .auth .auth-separator::before,
  .auth .auth-separator::after {
    display: none;
  }
  .auth .auth-side {
    float: none;
  }
}
@media (max-width: 380px) {
  .provider {
    font-size: 13px;
    gap: 5px;
  }
  .provider img {
    width: 19px;
  }
  .choices label {
    font-size: 12px;
    gap: 3px;
  }
}
</style>

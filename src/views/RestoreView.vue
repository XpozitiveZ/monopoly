<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { apiBase, resetPassword, restorePassword } from '@/mocks/api'

const router = useRouter()
const token = apiBase && new URLSearchParams(location.hash.slice(1)).get('token')
const password = ref('')
const passwordRetype = ref('')
const email = ref('')
const error = ref('')
const busy = ref(false)
const emailField = ref(null)
const resultDialog = ref(null)

onMounted(() => emailField.value?.focus())

async function submit() {
  if (busy.value) return
  error.value = ''
  busy.value = true
  try {
    if (token) {
      await resetPassword({ token, password: password.value, passwordRetype: passwordRetype.value })
      await router.replace('/auth')
      return
    }
    await restorePassword({ email: email.value })
    resultDialog.value?.showModal()
  } catch (cause) {
    error.value = cause.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="widther container restore">
    <div class="col-6 col-offset-3">
      <div class="block">
        <div class="title title-3">Восстановление пароля</div>
        <div class="paragraph">
          <form id="restore-form" class="form2" @submit.prevent="submit">
            <template v-if="token">
              <div class="form2-row">
                <label
                  >Новый пароль<input
                    v-model="password"
                    class="form-input"
                    type="password"
                    autocomplete="new-password"
                    minlength="4"
                    required
                /></label>
              </div>
              <div class="form2-row">
                <label
                  >Повторите пароль<input
                    v-model="passwordRetype"
                    class="form-input"
                    type="password"
                    autocomplete="new-password"
                    minlength="4"
                    required
                /></label>
              </div>
            </template>
            <div v-else class="form2-row">
              <label for="restore-form-email" class="form2-label">Электронная почта</label>
              <input
                id="restore-form-email"
                ref="emailField"
                v-model.trim="email"
                class="form-input"
                type="email"
                autocomplete="email"
                autocapitalize="off"
                placeholder="например, ivan@example.com"
                required
              />
            </div>
            <div v-if="error" class="form2-row" role="alert" style="color: var(--color-grapefruit)">
              {{ error }}
            </div>
            <div class="form2-row">
              <input
                class="btn btn-ok"
                type="submit"
                :value="busy ? 'Отправляем…' : 'Далее'"
                :disabled="busy"
              />
            </div>
          </form>
        </div>
      </div>
    </div>
    <dialog
      ref="resultDialog"
      class="block"
      aria-labelledby="restore-result"
      @close="router.push('/')"
    >
      <h2 id="restore-result" class="title title-4">Запрос принят</h2>
      <p v-if="apiBase">Если аккаунт существует, вы получите письмо со ссылкой для смены пароля.</p>
      <p v-else>Письмо не отправлено: восстановление пока работает в деморежиме.</p>
      <form method="dialog"><button class="btn btn-ok" type="submit">ОК</button></form>
    </dialog>
  </div>
</template>

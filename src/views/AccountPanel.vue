<script setup>
import { ref, onMounted } from 'vue'
import { auth, initAuth } from '@/stores/auth'
import { apiBase, request } from '@/mocks/api'
import defaultAvatar from '@/assets/images/default_avatar.png'

const busy = ref(false)
const status = ref('')
const blocked = ref([])
async function shuffle() {
  if (busy.value) return
  busy.value = true
  status.value = ''
  try {
    await request('/account/identicon', {})
    await initAuth()
    status.value = 'Новый узор сохранён'
  } catch (e) {
    status.value = e.message
  } finally {
    busy.value = false
  }
}
onMounted(async () => {
  try {
    blocked.value = await request('/blocks')
  } catch (e) {
    status.value = e.message
  }
})
async function media(kind, file) {
  if (busy.value) return
  busy.value = true
  status.value = ''
  try {
    if (file?.size > 4 * 1024 * 1024) throw new Error('Файл должен быть не больше 4 МБ.')
    const res = await fetch(apiBase + '/account/media/' + kind, {
      method: file ? 'PUT' : 'DELETE',
      body: file,
      credentials: 'include',
    })
    if (!res.ok) throw new Error((await res.json()).message)
    await initAuth()
    status.value = 'Изменения сохранены'
  } catch (e) {
    status.value = e.message
  } finally {
    busy.value = false
  }
}
async function unblock(nick) {
  try {
    await request('/blocks/' + encodeURIComponent(nick), null, 'DELETE')
    blocked.value = blocked.value.filter((n) => n !== nick)
  } catch (e) {
    status.value = e.message
  }
}
</script>
<template>
  <section v-if="auth.user">
    <h2 class="title title-2 title-noblock">Профиль</h2>
    <div class="block">
      <div
        class="cover"
        :style="auth.user.cover ? { backgroundImage: 'url(' + auth.user.cover + ')' } : {}"
      ></div>
      <div class="paragraph identity">
        <img :src="auth.user.avatar || defaultAvatar" alt="" /><strong>{{ auth.user.nick }}</strong>
      </div>
      <div class="paragraph">
        <p>JPEG или PNG, до 4 МБ и 8 мегапикселей.</p>
        <div
          v-for="(label, kind) in { avatar: 'Аватар', cover: 'Обложка' }"
          :key="kind"
          class="row"
        >
          <span>{{ label }}</span>
          <label class="btn btn-ok"
            >Загрузить<input
              type="file"
              accept="image/png,image/jpeg"
              :disabled="busy"
              @change="
                (e) => {
                  if (e.target.files[0]) media(kind, e.target.files[0])
                  e.target.value = ''
                }
              "
          /></label>
          <button
            v-if="kind === 'avatar' && auth.user.avatar?.startsWith('/api/v1/identicons/')"
            class="button"
            :disabled="busy"
            @click="shuffle"
          >
            Сменить узор
          </button>
          <button v-else-if="auth.user[kind]" class="button" :disabled="busy" @click="media(kind)">
            Удалить
          </button>
        </div>
        <div role="status">{{ status }}</div>
      </div>
    </div>
    <div class="block">
      <h3 class="title title-3">Чёрный список</h3>
      <div class="paragraph">
        <p v-if="!blocked.length">Заблокированных игроков нет.</p>
        <div v-for="nick in blocked" :key="nick" class="row">
          <span>{{ nick }}</span
          ><button class="button" @click="unblock(nick)">Разблокировать</button>
        </div>
      </div>
    </div>
  </section>
</template>
<style scoped>
.cover {
  height: 142px;
  background: linear-gradient(125deg, #2c4a6f, #3bafda) center/cover;
}
.identity,
.row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.identity img {
  width: 88px;
  height: 88px;
  object-fit: cover;
  border-radius: 50%;
  border: 4px solid var(--color-block-bg);
  margin-top: -55px;
}
.identity strong {
  font-size: 20px;
}
.row {
  padding: 10px 0;
  border-top: 1px solid var(--color-border-1);
}
.row span {
  margin-right: auto;
}
label {
  position: relative;
  cursor: pointer;
}
input {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: pointer;
}
label:focus-within {
  outline: 2px solid currentColor;
}
</style>

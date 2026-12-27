<script setup>
import { computed } from 'vue'
import SettingsBrowserPanel from './SettingsBrowserPanel.vue'
import SettingsProfilePanel from './SettingsProfilePanel.vue'
import AccountPanel from './AccountPanel.vue'
import { apiBase } from '@/mocks/api'
import SettingsSecurityPanel from './SettingsSecurityPanel.vue'
import SettingsSocialPanel from './SettingsSocialPanel.vue'
import { useRoute, useRouter } from 'vue-router'

const route = useRoute()
const router = useRouter()
const tab = computed(() => ['profile', 'security', 'social', 'browser'].includes(route.hash.slice(1)) ? route.hash.slice(1) : 'profile')
const panel = computed(() => ({ security: null, social: SettingsSocialPanel, browser: SettingsBrowserPanel })[tab.value])
const labels = [
  { id: 'profile', label: 'Профиль' },
  { id: 'security', label: 'Безопасность' },
  { id: 'social', label: 'Привязанные сервисы' },
  { id: 'browser', label: 'Браузер' },
]
function selectTab(id) {
  router.replace({ hash: `#${id}` })
}
</script>

<template>
  <div class="widther container settings">
    <div class="col-9 processing-default">
      <AccountPanel v-if="apiBase && tab === 'profile'" />
      <SettingsProfilePanel v-else-if="tab === 'profile'" />
      <SettingsSecurityPanel v-else-if="tab === 'security'" />
      <component :is="panel" v-else />
    </div>
    <div class="col-3">
      <div class="menu">
        <div class="title title-4">Настройки</div>
        <a v-for="item in labels" :key="item.id" class="menu-item" :class="{ _selected: tab === item.id }" :href="`/settings#${item.id}`" @click.prevent="selectTab(item.id)">{{ item.label }}</a>
      </div>
    </div>
  </div>
</template>


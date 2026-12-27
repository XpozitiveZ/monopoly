<script setup>
import { RouterView } from 'vue-router'
import { useGameStart } from '@/stores/gameStart'

useGameStart()
</script>

<template>
  <RouterView :key="$route.name === 'game' ? $route.params.roomId : undefined" />
</template>

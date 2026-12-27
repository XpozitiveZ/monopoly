import { createRouter, createWebHistory } from 'vue-router'
import HomeView from '@/views/HomeView.vue'
import GamesView from '@/views/GamesView.vue'
import FriendsView from '@/views/FriendsView.vue'
import ProfileView from '@/views/ProfileView.vue'
import SettingsView from '@/views/SettingsView.vue'
import AuthView from '@/views/AuthView.vue'
import RegisterView from '@/views/RegisterView.vue'
import RestoreView from '@/views/RestoreView.vue'
import { auth } from '@/stores/auth'
import MainLayout from '@/layouts/MainLayout.vue'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {path:'/replay/:roomId',name:'replay',component:()=>import('@/views/ReplayView.vue'),meta:{auth:true}},
    {
      path: '/game/:roomId',
      name: 'game',
      component: () => import('@/views/GameView.vue'),
      meta: { auth: true },
    },
    {
      path: '/',
      component: MainLayout,
      children: [
        { path: '', name: 'home', component: HomeView },
        { path: 'games', name: 'games', component: GamesView },
        { path: 'auth', name: 'auth', component: AuthView, meta: { guest: true } },
        { path: 'auth/service', name: 'oauth', component: () => import('@/views/ServiceLoginView.vue') },
        { path: 'reg', name: 'reg', component: RegisterView, meta: { guest: true } },
        { path: 'restore', name: 'restore', component: RestoreView, meta: { guest: true } },
        { path: 'friends', name: 'friends', component: FriendsView, meta: { auth: true } },
        { path: 'messages/:nick?', name: 'messages', component: () => import('@/views/MessagesView.vue'), meta: { auth: true } },
        { path: 'profile/:username/friends', name: 'profile-friends', component: FriendsView },
        { path: 'profile/:username?', name: 'profile', component: ProfileView },
        { path: 'settings', name: 'settings', component: SettingsView, meta: { auth: true } },
      ],
    },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
  scrollBehavior: () => ({ top: 0 }),
})

router.beforeEach((to) => {
  if (to.meta.auth && !auth.user) return { name: 'auth', query: { next: to.fullPath } }
  if (to.meta.guest && auth.user) return { name: 'games' }
})

export default router

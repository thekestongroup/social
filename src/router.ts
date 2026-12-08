import { createRouter, createWebHistory } from 'vue-router'
import SocialLayout from './pages/SocialLayout.vue'

export const router = createRouter({
  history: createWebHistory(),
  scrollBehavior: () => ({ top: 0 }),
  routes: [
    {
      path: '/',
      component: SocialLayout,
      children: [
        { path: '', component: () => import('./pages/Feed.vue') },
        { path: 'shorts', component: () => import('./pages/Shorts.vue') },
        { path: 'watch', component: () => import('./pages/Watch.vue') },
        { path: 'watch/:id', component: () => import('./pages/Video.vue'), props: true },
        { path: 'messages/:id?', component: () => import('./pages/Messages.vue'), props: true },
        { path: 'spaces', component: () => import('./pages/Spaces.vue') },
        { path: 'spaces/:id/:channel?', component: () => import('./pages/Space.vue'), props: true },
        { path: 'people', component: () => import('./pages/People.vue') },
        { path: 'people/:id', component: () => import('./pages/Profile.vue'), props: true },
        { path: 'organisation', component: () => import('./pages/Organisation.vue') },
        { path: 'saved', component: () => import('./pages/Saved.vue') },
      ],
    },
  ],
})

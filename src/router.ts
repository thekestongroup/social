import { nextTick } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import { t } from './i18n'
import { currentUser, loginHint, parseLoginHint, signIn, userManager, withoutLoginHint } from './lib/auth'

declare module 'vue-router' {
  interface RouteMeta {
    /** The page's title, as a key in src/locales (the tab shows "<title> – Keston Social"). */
    title?: string
    /** Signing in isn't needed (the sign-in callback). */
    public?: boolean
    /** The page fills the screen under the header (chats, servers): no footer, no page scrolling. */
    fill?: boolean
  }
}

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/callback', component: () => import('./pages/Callback.vue'), meta: { public: true, title: 'titles.signingIn' } },
    {
      path: '/',
      component: () => import('./pages/SocialLayout.vue'),
      children: [
        { path: '', component: () => import('./pages/Home.vue'), meta: { title: 'titles.home' } },
        { path: 'posts/:id', component: () => import('./pages/PostPage.vue'), props: true, meta: { title: 'titles.post' } },
        // Videos and Shorts: one Watch page (Videos first), a tab each (the old addresses go to their tab).
        { path: 'watch/:tab(shorts|videos)?', component: () => import('./pages/Watch.vue'), props: true, meta: { title: 'titles.watch' } },
        { path: 'shorts', redirect: '/watch/shorts' },
        { path: 'videos', redirect: '/watch/videos' },
        { path: 'messages/:id?', component: () => import('./pages/Messages.vue'), props: true, meta: { title: 'titles.messages', fill: true } },
        { path: 'servers', component: () => import('./pages/Servers.vue'), meta: { title: 'titles.servers' } },
        { path: 'servers/:id/:channel?', component: () => import('./pages/ServerPage.vue'), props: true, meta: { title: 'titles.server', fill: true } },
        { path: 'invites/:code', component: () => import('./pages/InvitePage.vue'), props: true, meta: { title: 'titles.invite' } },
        { path: 'directory', component: () => import('./pages/Directory.vue'), meta: { title: 'titles.directory' } },
        { path: 'directory/:id', component: () => import('./pages/Profile.vue'), props: true, meta: { title: 'titles.profile' } },
        { path: 'bookmarks', component: () => import('./pages/Bookmarks.vue'), meta: { title: 'titles.bookmarks' } },
        { path: 'tags/:tag', component: () => import('./pages/Tag.vue'), props: true, meta: { title: 'titles.tag' } },
        { path: 'settings', component: () => import('./pages/Settings.vue'), meta: { title: 'titles.settings' } },
        { path: ':rest(.*)*', component: () => import('./pages/NotFound.vue'), meta: { title: 'titles.notFound' } },
      ],
    },
  ],
})

// Everything but the callback needs signing in with Keston ID.
router.beforeEach(async (to) => {
  if (to.meta.public) return
  const user = await currentUser()
  // Sent here for a different account (?login_hint, e.g. from another Keston
  // app's launcher): sign in again as that one.
  const hint = loginHint(to.fullPath)
  const wanted = hint ? parseLoginHint(hint) : undefined
  if (!user || (wanted && wanted.email.toLowerCase() !== String(user.profile.email ?? '').toLowerCase())) {
    if (user) await userManager.removeUser()
    await signIn(to.fullPath)
    return false
  }
  if (hint) return withoutLoginHint(to.fullPath)
})

router.afterEach((to, from) => {
  document.title = to.meta.title ? t('titles.page', { page: t(to.meta.title) }) : t('app.name')
  if (!from.matched.length) return
  void nextTick(() => document.querySelector<HTMLElement>('main h1')?.focus({ preventScroll: true }))
})

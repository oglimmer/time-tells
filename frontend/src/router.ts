import { createRouter, createWebHistory } from 'vue-router'
import { useUser } from './composables/useUser'

declare module 'vue-router' {
  interface RouteMeta {
    admin?: boolean
  }
}

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: () => import('./views/HomeView.vue') },
    { path: '/t/:slug', component: () => import('./views/TimelineView.vue'), props: true },
    { path: '/t/:slug/e/:eventId', component: () => import('./views/StoryView.vue'), props: true },
    {
      path: '/admin',
      component: () => import('./views/AdminLayout.vue'),
      meta: { admin: true },
      children: [
        { path: '', component: () => import('./views/AdminListView.vue') },
        { path: 'timelines/new', component: () => import('./views/AdminEditorView.vue') },
        { path: 'timelines/:id', component: () => import('./views/AdminEditorView.vue'), props: true },
      ],
    },
    { path: '/:pathMatch(.*)*', component: () => import('./views/NotFoundView.vue') },
  ],
  // a hash (#e-<id>) is scrolled to by TimelineView once its data has loaded
  scrollBehavior: (to, _from, saved) => saved ?? (to.hash ? false : { top: 0 }),
})

router.beforeEach(async (to) => {
  if (!to.matched.some((r) => r.meta.admin)) return true
  if (await useUser().loadUser()) return true
  window.location.href = '/auth/login'
  return false
})

export default router

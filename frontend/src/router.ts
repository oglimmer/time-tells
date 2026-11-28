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
      path: '/create',
      component: () => import('./views/AdminLayout.vue'),
      meta: { admin: true },
      children: [
        { path: '', component: () => import('./views/AdminListView.vue') },
        { path: 'timelines/new', component: () => import('./views/AdminEditorView.vue') },
        { path: 'timelines/:id', component: () => import('./views/AdminEditorView.vue'), props: true },
      ],
    },
    // old links and bookmarks
    { path: '/admin/:rest(.*)*', redirect: (to) => to.fullPath.replace(/^\/admin/, '/create') },
    { path: '/privacy', component: () => import('./views/PrivacyView.vue') },
    { path: '/terms', component: () => import('./views/TermsView.vue') },
    { path: '/imprint', component: () => import('./views/ImprintView.vue') },
    { path: '/:pathMatch(.*)*', component: () => import('./views/NotFoundView.vue') },
  ],
  // a hash (#e-<id>) is scrolled to by TimelineView once its data has loaded
  scrollBehavior: (to, _from, saved) => saved ?? (to.hash ? false : { top: 0 }),
})

// Timeline card <-> story: zoom with a same-document view transition.
const TIMELINE = '/t/:slug'
const STORY = '/t/:slug/e/:eventId'
const CARD_PARTS = [
  ['.card', 'story-card'],
  ['.when', 'story-date'],
  ['.card h2', 'story-title'],
  ['.card > img', 'story-image'],
] as const

// names must be unique at snapshot time, so only the card in play carries them (StoryView names its side in CSS)
function nameCard(eventId: string, on: boolean) {
  const entry = document.getElementById(`e-${eventId}`)
  for (const [sel, name] of CARD_PARTS) {
    entry?.querySelector<HTMLElement>(sel)?.style.setProperty('view-transition-name', on ? name : null)
  }
}

let finishUpdate: (() => void) | null = null

router.beforeResolve((to, from) => {
  const fwd = from.matched[0]?.path === TIMELINE && to.matched[0]?.path === STORY
  const back = from.matched[0]?.path === STORY && to.matched[0]?.path === TIMELINE
  if (!(fwd || back) || to.params.slug !== from.params.slug) return
  if (!document.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) return
  const eventId = String((fwd ? to : from).params.eventId)
  if (fwd) nameCard(eventId, true)
  // hold the navigation until the old state is captured, then let the update callback wait for the new view
  return new Promise<void>((proceed) => {
    const vt = document.startViewTransition(
      () =>
        new Promise<void>((done) => {
          finishUpdate = () => {
            if (back) nameCard(eventId, true)
            done()
          }
          proceed()
        }),
    )
    vt.finished.finally(() => nameCard(eventId, false))
  })
})

router.afterEach(() => {
  const finish = finishUpdate
  finishUpdate = null
  // a task, so the new view's render, its nextTick work and the router's scroll restore have all run
  if (finish) setTimeout(finish)
})

router.beforeEach(async (to) => {
  if (!to.matched.some((r) => r.meta.admin)) return true
  if (await useUser().loadUser()) return true
  window.location.href = '/auth/login'
  return false
})

export default router

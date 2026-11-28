<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'

const links = [
  { to: '/', label: 'Time Tells' },
  { to: '/privacy', label: 'Privacy' },
  { to: '/terms', label: 'Terms' },
  { to: '/imprint', label: 'Imprint' },
  { to: '/create', label: 'Create' },
]

// The corner menu shows only while the footer is out of view.
const footer = ref<HTMLElement | null>(null)
const menu = ref<HTMLElement | null>(null)
const footerVisible = ref(true)
let observer: IntersectionObserver | undefined

onMounted(() => {
  observer = new IntersectionObserver(([entry]) => {
    footerVisible.value = entry.isIntersecting
    if (entry.isIntersecting) menu.value?.hidePopover()
  })
  if (footer.value) observer.observe(footer.value)
})
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <footer ref="footer" class="site-foot">
    <nav aria-label="Legal">
      <RouterLink v-for="l in links" :key="l.to" :to="l.to">{{ l.label }}</RouterLink>
    </nav>
  </footer>

  <button
    v-show="!footerVisible"
    class="menu-btn"
    popovertarget="site-menu"
    aria-label="Menu: Privacy, Terms, Imprint"
  >
    <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
      <path d="M4 7h16M4 12h16M4 17h16" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
    </svg>
  </button>
  <nav id="site-menu" ref="menu" popover class="menu" aria-label="Legal">
    <RouterLink v-for="l in links" :key="l.to" :to="l.to" @click="menu?.hidePopover()">{{ l.label }}</RouterLink>
  </nav>
</template>

<style scoped>
.site-foot {
  max-width: 64rem;
  width: 100%;
  margin: 0 auto;
  padding: 1.5rem 1.25rem 2rem;
  border-top: 1px solid var(--rule);
  font-size: 0.875rem;
}
.site-foot nav {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem 1.5rem;
}
a {
  color: var(--muted);
}
a.router-link-exact-active {
  color: var(--ink);
  text-decoration: none;
}

.menu-btn {
  position: fixed;
  right: 1rem;
  bottom: 1rem;
  z-index: 10;
  display: grid;
  place-items: center;
  width: 2.75rem;
  height: 2.75rem;
  padding: 0;
  border: 1px solid var(--rule);
  border-radius: 50%;
  background: var(--surface);
  color: var(--ink);
  box-shadow: var(--shadow);
  cursor: pointer;
}
.menu-btn:hover {
  border-color: var(--muted);
}

/* popover: opens above the button, closes on outside click or Esc */
.menu {
  inset: auto 1rem 4.25rem auto;
  margin: 0;
  padding: 0.5rem 0;
  min-width: 10rem;
  border: 1px solid var(--rule);
  border-radius: var(--radius);
  background: var(--surface);
  box-shadow: var(--shadow);
  font-size: 0.9375rem;
}
.menu:popover-open {
  display: grid;
}
.menu a {
  padding: 0.45rem 1rem;
  text-decoration: none;
}
.menu a:hover {
  background: var(--accent-soft);
  color: var(--ink);
}
</style>

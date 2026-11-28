<template>
  <footer class="site-foot">
    <nav aria-label="Legal">
      <RouterLink to="/">Time Tells</RouterLink>
      <RouterLink to="/privacy">Privacy</RouterLink>
      <RouterLink to="/terms">Terms</RouterLink>
      <RouterLink to="/imprint">Imprint</RouterLink>
      <RouterLink to="/admin">Admin</RouterLink>
    </nav>
  </footer>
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
nav {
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
</style>

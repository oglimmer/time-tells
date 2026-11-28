<template>
  <main class="nf">
    <h1>Page not found</h1>
    <p>This address does not lead anywhere.</p>
    <RouterLink to="/">Go to all timelines</RouterLink>
  </main>
</template>

<style scoped>
.nf {
  max-width: 34rem;
  margin: 0 auto;
  padding: 8rem 1.25rem;
  display: grid;
  gap: 1rem;
}
h1 {
  font-size: 2.5rem;
}
</style>

<script setup lang="ts">
import SiteFooter from './components/SiteFooter.vue'
</script>

<template>
  <div class="app">
    <RouterView />
    <SiteFooter />
  </div>
</template>

<style scoped>
/* footer sits at the bottom of short pages and after the content of long ones */
.app {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}
.app > :first-child {
  flex: 1;
}
</style>

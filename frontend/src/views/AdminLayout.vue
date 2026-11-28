<script setup lang="ts">
import { ref } from 'vue'
import { errMsg } from '../api'
import { useUser } from '../composables/useUser'

const { user, logout } = useUser()
const error = ref('')

async function onLogout() {
  try {
    await logout()
  } catch (e) {
    error.value = errMsg(e, 'Logging out failed. Try again.')
  }
}
</script>

<template>
  <div class="admin">
    <header class="bar">
      <RouterLink to="/create" class="brand">Time Tells <span>create</span></RouterLink>
      <div class="who">
        <span v-if="user" class="user" :title="user.email">{{ user.name || user.email }}</span>
        <button type="button" class="btn" @click="onLogout">Log out</button>
      </div>
    </header>
    <p v-if="error" class="error wrap" role="alert">{{ error }}</p>
    <main class="wrap">
      <RouterView />
    </main>
  </div>
</template>

<style scoped>
.bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  flex-wrap: wrap;
  padding: 0.75rem 1.25rem;
  border-bottom: 1px solid var(--rule);
  background: var(--surface);
}
.brand {
  font-family: var(--serif);
  font-size: 1.25rem;
  color: var(--ink);
  text-decoration: none;
}
.brand span {
  font-style: italic;
  color: var(--muted);
}
.who {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  font-size: 0.875rem;
  min-width: 0;
}
.user {
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wrap {
  max-width: 56rem;
  margin: 0 auto;
  padding: 2rem 1.25rem 5rem;
}
p.wrap {
  margin-top: 1rem;
  padding: 0.5rem 0.75rem;
}
</style>

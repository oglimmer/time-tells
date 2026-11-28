import { ref } from 'vue'
import { api, errStatus } from '../api'
import type { User } from '../types'

const user = ref<User | null>(null)

/** Loads the session user once; returns null when not logged in (401). */
async function loadUser(): Promise<User | null> {
  if (user.value) return user.value
  try {
    user.value = await api.me()
  } catch (e) {
    if (errStatus(e) !== 401) throw e
    user.value = null
  }
  return user.value
}

async function logout(deleteAccount = false) {
  await (deleteAccount ? api.deleteAccount() : api.logout())
  user.value = null
  window.location.href = '/'
}

export const useUser = () => ({ user, loadUser, logout })

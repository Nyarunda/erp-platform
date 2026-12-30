import { defineStore } from 'pinia'
import { ref } from 'vue'
import { ApiError, call, type Me } from '../api'

export const useSession = defineStore('session', () => {
  /** Empty when nobody is signed in, or when it is not known yet. */
  const me = ref<Me | null>(null)

  async function load() {
    try {
      me.value = await call<Me>('GET', 'me')
    } catch (e) {
      me.value = null
      if (!(e instanceof ApiError && e.status === 401)) throw e
    }
  }

  async function signOut() {
    await call('POST', 'sign-out')
    me.value = null
  }

  /** Hides what the user cannot do. The server makes the real check. */
  const can = (permission: string) => me.value?.permissions.includes(permission) ?? false

  return { me, load, signOut, can }
})

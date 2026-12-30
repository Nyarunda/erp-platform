import { defineStore } from 'pinia'
import { ref } from 'vue'
import { ApiError, call } from '../api'

/** The number on the bell. */
export const useNotifications = defineStore('notifications', () => {
  const unread = ref(0)

  async function count() {
    try {
      unread.value = (await call<{ unread: number }>('GET', 'notifications/unread')).unread
    } catch (e) {
      if (!(e instanceof ApiError)) throw e // without an answer the old number stays
    }
  }

  return { unread, count }
})

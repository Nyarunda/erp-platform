import { defineStore } from 'pinia'
import { ref } from 'vue'

const shownFor = 6_000

/** Short messages in the corner that go away by themselves. Errors belong on the page, not here. */
export const useToasts = defineStore('toasts', () => {
  const list = ref<{ id: number; text: string }[]>([])
  let last = 0

  const close = (id: number) => (list.value = list.value.filter((t) => t.id !== id))

  function show(text: string) {
    const id = ++last
    list.value = [...list.value.slice(-3), { id, text }]
    setTimeout(() => close(id), shownFor)
  }

  return { list, show, close }
})

import { onMounted, watch } from 'vue'
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router'
import { useAction } from './useAction'

/** For a page whose address holds everything that is chosen, so that back and bookmarks work. Each change loads it again. */
export function useAddress(path: string, load: () => Promise<void>) {
  const { busy, error, run } = useAction()
  const route = useRoute()
  const router = useRouter()

  const asked = (name: string) => (typeof route.query[name] === 'string' ? route.query[name] : undefined)
  const numberOf = (name: string) => Number(asked(name)) || null
  /** One that can be in the address several times. */
  const numbersOf = (name: string) => [route.query[name]].flat().map(Number).filter(Boolean)

  let shown = ''
  /** Loads until the page shows what the address asks for, as it can change in the meantime. */
  async function refresh() {
    while (!busy.value && route.path === path && shown !== route.fullPath) {
      shown = route.fullPath
      await run(load)
    }
  }
  watch(() => route.fullPath, refresh)
  onMounted(refresh)

  /** Runs other work of the page, and then notices whether the address has changed. */
  async function runHere(work: () => Promise<unknown>) {
    await run(work)
    await refresh()
  }

  /** Opens an address. The same one again reads it again, as something may have been posted since. */
  async function go(next: RouteLocationRaw) {
    if (router.resolve(next).fullPath !== route.fullPath) return void (await router.push(next))
    shown = ''
    await refresh()
  }

  return { busy, error, run: runHere, asked, numberOf, numbersOf, go }
}

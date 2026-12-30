import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { call, type Account, type Dimension, type FiscalYear } from './api'
import { today } from './journals'
import { yearToDate } from './periods'
import { useAction } from './useAction'
import { useCompany } from './useCompany'

/**
 * What the trial balance and the ledger share. The address holds everything that is chosen, so that
 * the back button returns to the same view. Each change of the address loads the page again.
 */
export function useLedgerView(path: string, load: () => Promise<void>) {
  const { companies, companyId, company, may } = useCompany('ledger.view')
  const { busy, error, run } = useAction()
  const route = useRoute()
  const router = useRouter()

  const years = ref<FiscalYear[]>()
  const accounts = ref<Account[]>([])
  const dimensions = ref<Dimension[]>([])

  const asked = (name: string) => (typeof route.query[name] === 'string' ? route.query[name] : undefined)
  const numberOf = (name: string) => Number(asked(name)) || null
  const usual = computed(() => yearToDate(years.value ?? [], today()))
  // An empty first date is a choice too: from the beginning.
  const from = computed(() => asked('from') ?? usual.value.from)
  const to = computed(() => asked('to') ?? usual.value.to)
  const accountId = computed(() => numberOf('account'))
  const valueId = computed(() => numberOf('value'))
  /** One customer, supplier or other account with a type, instead of an account. */
  const subId = computed(() => numberOf('sub'))

  let prepared: number | undefined
  async function prepare() {
    companyId.value = (companies.value.find((c) => c.id === numberOf('company')) ?? companies.value[0])?.id
    if (prepared === companyId.value) return
    const own = `companies/${companyId.value}`
    const [y, a, d] = await Promise.all([
      call<FiscalYear[]>('GET', `${own}/years`),
      call<Account[]>('GET', `${own}/accounts`),
      call<Dimension[]>('GET', 'dimensions'),
    ])
    years.value = y
    accounts.value = a
    dimensions.value = d.filter((one) => one.companyIds.includes(companyId.value!))
    prepared = companyId.value
  }

  let shown = ''
  /** Loads until the page shows what the address asks for, as it can change in the meantime. */
  async function refresh() {
    while (!busy.value && route.path === path && shown !== route.fullPath) {
      shown = route.fullPath
      await run(async () => {
        await prepare()
        if (companyId.value !== undefined) await load()
      })
    }
  }
  watch(() => route.fullPath, refresh, { immediate: true })

  /** Runs other work of the page, and then notices whether the address has changed. */
  async function runHere(work: () => Promise<unknown>) {
    await run(work)
    await refresh()
  }

  type Choice = { company?: number; account?: number | null; sub?: number | null; from?: string; to?: string; value?: number | null }
  /** The address of a view with these changes. */
  const address = (page: string, changes: Choice = {}) => {
    const all: Choice = { company: companyId.value, account: accountId.value, sub: subId.value, from: from.value, to: to.value, value: valueId.value, ...changes }
    if (page === '/trial-balance') {
      delete all.account
      delete all.sub
    }
    return { path: page, query: Object.fromEntries(Object.entries(all).filter(([, v]) => v !== null && v !== undefined)) }
  }
  /** The same choice again reads it again, as something may have been posted since. */
  async function choose(changes: Choice) {
    const next = address(path, changes)
    if (router.resolve(next).fullPath !== route.fullPath) return void (await router.push(next))
    shown = ''
    await refresh()
  }
  /** Another company has its own accounts and years, so nothing else is kept. */
  const chooseCompany = (id: number) => router.push({ path, query: { company: id } })

  /** Reads one of the two reports for what is chosen. */
  const read = <T>(report: string, more: Record<string, string> = {}) => {
    const query = new URLSearchParams({ from: from.value, to: to.value, ...(valueId.value ? { value: String(valueId.value) } : {}), ...more })
    return call<T>('GET', `companies/${companyId.value}/${report}?${query}`)
  }

  return { companies, companyId, company, may, busy, error, run: runHere, years, accounts, dimensions, from, to, accountId, valueId, subId, address, choose, chooseCompany, read }
}

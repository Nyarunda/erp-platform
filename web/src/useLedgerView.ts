import { computed, ref } from 'vue'
import { useRouter, type LocationQueryRaw } from 'vue-router'
import { call, type Account, type Dimension, type FiscalYear } from './api'
import { today } from './journals'
import { yearToDate } from './periods'
import { useAddress } from './useAddress'
import { useCompany } from './useCompany'

/**
 * What the trial balance and the ledger share. The address holds everything that is chosen, so that
 * the back button returns to the same view. Each change of the address loads the page again.
 */
export function useLedgerView(path: string, load: () => Promise<void>) {
  const { companies, companyId, company, may } = useCompany('ledger.view')
  const router = useRouter()

  const years = ref<FiscalYear[]>()
  const accounts = ref<Account[]>([])
  const dimensions = ref<Dimension[]>([])

  const usual = computed(() => yearToDate(years.value ?? [], today()))
  // An empty first date is a choice too: from the beginning.
  const from = computed(() => asked('from') ?? usual.value.from)
  const to = computed(() => asked('to') ?? usual.value.to)
  const accountId = computed(() => numberOf('account'))
  /** Several values only come from a figure of a statement. */
  const valueIds = computed(() => numbersOf('value'))
  const valueId = computed(() => valueIds.value[0] ?? null)
  /** One customer, supplier or other account with a type, instead of an account. */
  const subId = computed(() => numberOf('sub'))
  /** What names a figure of a statement, instead of an account. */
  const figure = computed(() => {
    const parts = ['report', 'version', 'row', 'category', 'own', 'without'].map((name) => [name, asked(name)])
    return asked('row') ? (Object.fromEntries(parts.filter(([, v]) => v !== undefined)) as Record<string, string>) : undefined
  })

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

  const { busy, error, run, asked, numberOf, numbersOf, go } = useAddress(path, async () => {
    await prepare()
    if (companyId.value !== undefined) await load()
  })

  type Choice = { company?: number; account?: number | null; sub?: number | null; from?: string; to?: string; value?: number | null }
  /** The address of a view with these changes. */
  const address = (page: string, changes: Choice = {}) => {
    const own = page === path && !('account' in changes) && !('sub' in changes) ? figure.value : undefined
    const all: Record<string, unknown> = { ...own, company: companyId.value, account: accountId.value, sub: subId.value, from: from.value, to: to.value, value: own ? valueIds.value : valueId.value, ...changes }
    if (page === '/trial-balance') {
      delete all.account
      delete all.sub
    }
    return { path: page, query: Object.fromEntries(Object.entries(all).filter(([, v]) => v !== null && v !== undefined)) as LocationQueryRaw }
  }
  const choose = (changes: Choice) => go(address(path, changes))
  /** Another company has its own accounts and years, so nothing else is kept. */
  const chooseCompany = (id: number) => router.push({ path, query: { company: id } })

  /** Reads one of the two reports for what is chosen. */
  const read = <T>(report: string, more: Record<string, string> = {}) => {
    const query = new URLSearchParams({ from: from.value, to: to.value })
    for (const id of figure.value ? valueIds.value : valueIds.value.slice(0, 1)) query.append('value', String(id))
    for (const [name, value] of Object.entries(more)) query.append(name, value)
    return call<T>('GET', `companies/${companyId.value}/${report}?${query}`)
  }

  return { companies, companyId, company, may, busy, error, run, years, accounts, dimensions, from, to, accountId, valueId, valueIds, subId, figure, address, choose, chooseCompany, read }
}

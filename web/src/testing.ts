import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, vi } from 'vitest'
import type { Me, SubAccounts, Value } from './api'
import App from './App.vue'
import { router } from './router'

/** Shared by the page tests: a server that gives set answers, and the whole app in front of it. */

type Answer = { status?: number; body?: unknown }
export const answers: Record<string, Answer | ((body: unknown) => Answer)> = {}
export const sent: { address: string; body: unknown }[] = []

const everything = [
  'accounts.manage', 'accounts.view', 'activity.view', 'approvals.manage', 'approvals.view', 'companies.manage', 'dimensions.manage',
  'journals.adjust', 'journals.post', 'journals.view', 'ledger.view', 'periods.manage', 'periods.reopen', 'periods.view', 'posting.manage', 'reports.manage', 'reports.view', 'roles.manage', 'subaccounts.manage', 'users.manage',
]
export const me: Me = {
  organisation: 'Demo',
  userId: 1,
  name: 'Asha',
  email: 'asha@demo.example',
  permissions: everything,
  companies: [{ id: 5, code: 'ONE', name: 'First company', currency: 'KES', permissions: everything }],
}

const value = { dimensionId: 3, group: false, active: true }
export const branches: Value[] = [
  { ...value, id: 31, code: 'COAST', name: 'Coast', parentId: null, group: true },
  { ...value, id: 32, code: 'MSA', name: 'Mombasa', parentId: 31 },
  { ...value, id: 33, code: 'NBO', name: 'Nairobi', parentId: null },
]

export const noSubs: SubAccounts = {
  types: [
    { code: 'customer', name: 'Customer', plural: 'Customers', accountTypes: ['receivable'], taxed: true },
    { code: 'supplier', name: 'Supplier', plural: 'Suppliers', accountTypes: ['payable'], taxed: true },
    { code: 'bank', name: 'Bank account', plural: 'Bank accounts', accountTypes: ['bank', 'cash'], taxed: false },
  ],
  groups: [],
  accounts: [],
}
/** Shops post to account 3, and dollar accounts to account 2. */
export const subs: SubAccounts = {
  ...noSubs,
  groups: [{ id: 1, type: 'customer', name: 'Shops', accountId: 3 }, { id: 2, type: 'bank', name: 'Dollars', accountId: 2 }],
  accounts: [
    { id: 6, type: 'customer', groupId: 1, code: 'C1', name: 'Amina Stores', active: true, taxGroupId: null },
    { id: 7, type: 'customer', groupId: 1, code: 'C2', name: 'Juma Traders', active: false, taxGroupId: null },
    { id: 8, type: 'bank', groupId: 2, code: 'USD1', name: 'City Bank 001', active: true, taxGroupId: null },
  ],
}

beforeEach(() => {
  localStorage.clear()
  sent.length = 0
  for (const address of Object.keys(answers)) delete answers[address]
  answers['GET me'] = { body: me }
  answers['GET companies/5/sub-accounts'] = { body: noSubs }
  answers['GET companies/5/tax'] = { body: { rounding: 'line', codes: [], rules: [] } }
  answers['GET item-setup'] = { body: { taxGroups: [], categories: [] } }
  answers['GET notifications/unread'] = { body: { unread: 0 } }
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init: RequestInit) => {
      const address = `${init.method} ${url.replace('/api/', '')}`
      const body = init.body ? JSON.parse(init.body as string) : undefined
      sent.push({ address, body })
      const found = answers[address]
      if (!found) throw new Error(`no answer for ${address}`)
      const answer = typeof found === 'function' ? found(body) : found
      return answer.body === undefined
        ? new Response(null, { status: answer.status ?? 204 })
        : Response.json(answer.body, { status: answer.status ?? 200 })
    }),
  )
})

export type Page = ReturnType<typeof mount>
enableAutoUnmount(afterEach)

export async function open(address: string): Promise<Page> {
  const pinia = createPinia()
  setActivePinia(pinia)
  // The router is shared between tests, so go somewhere neutral first.
  await router.replace('/status')
  await router.replace(address)
  const page = mount(App, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return page
}

/** Presses the button that a screen reader would call this. */
export async function press(page: Page, text: string) {
  await page.findAll('button').find((b) => (b.attributes('aria-label') ?? b.text()) === text)!.trigger('click')
  await flushPromises()
}

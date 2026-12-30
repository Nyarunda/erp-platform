import { flushPromises } from '@vue/test-utils'
import { beforeEach, expect, test } from 'vitest'
import type { Account, AccountRule, AccountRules, ItemSetup, TaxSetup } from '../api'
import { answers, branches, me, open, press, sent, subs, type Page } from '../testing'

const account = { parentId: null, group: false, categoryId: 1, type: 'general', currency: null, active: true, control: false, keptFor: '' }
const accounts: Account[] = [
  { ...account, id: 1, code: '4000', name: 'Sales', categoryId: 2 },
  { ...account, id: 2, code: '4100', name: 'Export', categoryId: 2 },
  { ...account, id: 3, code: '6100', name: 'Rent', categoryId: 3 },
  { ...account, id: 4, code: '2200', name: 'VAT', type: 'tax' },
]
const category = { code: 'X', name: 'X', parentId: null, cashFlowClass: null, ifrs18Class: null }
const items: ItemSetup = {
  taxGroups: [{ id: 1, kind: 'party', code: 'ABROAD', name: 'Abroad' }, { id: 2, kind: 'item', code: 'FOOD', name: 'Food' }],
  categories: [{ id: 7, code: 'BREAD', name: 'Bread', taxGroupId: 2 }],
}
const vat = { id: 4, code: 'VAT', name: 'Value added tax', kind: 'taxed', outputAccountId: 4, inputAccountId: 4, active: true, rates: [{ from: '2026-01-01', rate: '16', recoverable: '100' }] }
const tax: TaxSetup = {
  rounding: 'line', codes: [vat],
  rules: [{ id: 1, side: 'sales', partyGroupId: null, itemGroupId: null, priority: 0, taxCodeId: 4 }, { id: 2, side: 'sales', partyGroupId: 1, itemGroupId: null, priority: 0, taxCodeId: null }],
}
const rule: AccountRule = { id: 1, role: 'income', document: null, groupId: null, categoryId: null, valueId: null, priority: 0, accountId: 1 }
const setup: AccountRules = {
  documents: [
    { code: 'journal', name: 'Journal', party: '', side: '', role: '', credit: false },
    { code: 'sales_invoice', name: 'Sales invoice', party: 'customer', side: 'sales', role: 'income', credit: false },
    { code: 'purchase_invoice', name: 'Purchase invoice', party: 'supplier', side: 'purchases', role: 'cost', credit: false },
  ],
  roles: [{ code: 'income', name: 'Income', party: 'customer', kinds: ['income'] }, { code: 'cost', name: 'Cost', party: 'supplier', kinds: ['expense', 'asset'] }],
  rules: [rule, { ...rule, id: 2, categoryId: 7, accountId: 2 }],
}

beforeEach(() => {
  answers['GET companies/5/accounts'] = { body: accounts }
  answers['GET categories'] = { body: [{ ...category, id: 1, kind: 'liability' }, { ...category, id: 2, kind: 'income' }, { ...category, id: 3, kind: 'expense' }] }
  answers['GET dimensions'] = { body: [{ id: 3, code: 'BRANCH', name: 'Branch', column: 1, companyIds: [5], values: branches }] }
  answers['GET companies/5/sub-accounts'] = { body: subs }
  answers['GET companies/5/tax'] = { body: tax }
  answers['GET companies/5/account-rules'] = { body: setup }
  answers['GET item-setup'] = { body: items }
})

const lastSent = () => sent.findLast((s) => !s.address.startsWith('GET'))
const submit = async (page: Page, button: string) => {
  await page.findAll('main form').find((f) => f.findAll('button').some((b) => b.text() === button))!.trigger('submit')
  await flushPromises()
}
const rows = (page: Page, table: number) => page.findAll('table')[table]!.findAll('tbody tr').map((r) => r.findAll('td').slice(0, -1).map((c) => c.text()))

test('adds a rate to a tax code', async () => {
  answers['PUT companies/5/tax-codes/4'] = {}
  const page = await open('/tax')
  expect(rows(page, 0)).toEqual([['VAT Value added tax', 'Taxed', '16% from 1 Jan 2026', 'Sales: 2200 VATPurchases: 2200 VAT']])
  await press(page, 'Change Value added tax')
  await press(page, 'Add rate')
  await page.get('[name=from-1]').setValue('2026-07-01')
  await page.get('[name=rate-1]').setValue('14')
  await submit(page, 'Cancel')
  expect(lastSent()).toEqual({ address: 'PUT companies/5/tax-codes/4', body: { ...vat, rates: [...vat.rates, { from: '2026-07-01', rate: '14', recoverable: '100' }] } })
  expect(page.text()).toContain('Value added tax saved')
})

test('an exempt code has no rates and accounts', async () => {
  answers['POST companies/5/tax-codes'] = { status: 422, body: { error: 'Another tax code has this code.' } }
  const page = await open('/tax')
  await press(page, 'Add tax code')
  await page.get('[name=code]').setValue('EX')
  await page.get('[name=name]').setValue('Exempt')
  await page.get('[name=output]').setValue(4)
  await page.get('[name=kind]').setValue('exempt')
  expect(page.find('[name=rate-0]').exists()).toBe(false)
  await submit(page, 'Cancel')
  expect(lastSent()?.body).toMatchObject({ kind: 'exempt', outputAccountId: null, rates: [] })
  expect(page.get('[role=alert] p').text()).toBe('Another tax code has this code.')
  expect((page.get('[name=code]').element as HTMLInputElement).value).toBe('EX') // the form stays
})

test('shows the strongest tax rule first and adds one', async () => {
  answers['POST companies/5/tax-rules'] = {}
  answers['PUT companies/5/tax'] = {}
  const page = await open('/tax')
  expect(rows(page, 1)).toEqual([['On sales', 'Abroad', 'All', '0', 'No tax'], ['On sales', 'All', 'All', '0', 'VAT']])
  await press(page, 'Add tax rule')
  await page.get('[name=item-group]').setValue(2)
  await page.get('[name=priority]').setValue(5)
  await submit(page, 'Cancel')
  expect(lastSent()?.body).toEqual({ id: 0, side: 'sales', partyGroupId: null, itemGroupId: 2, priority: 5, taxCodeId: 4 })
  await page.get('[name=rounding]').setValue('document')
  await submit(page, 'Save rounding')
  expect(lastSent()).toEqual({ address: 'PUT companies/5/tax', body: { rounding: 'document' } })
})

test('adds a tax group and a category for all companies', async () => {
  answers['POST tax-groups'] = {}
  answers['POST item-categories'] = {}
  let page = await open('/tax')
  await press(page, 'Add tax group')
  await page.get('[name=group-code]').setValue('NGO')
  await page.get('[name=group-name]').setValue('Charities')
  await submit(page, 'Cancel')
  expect(lastSent()).toEqual({ address: 'POST tax-groups', body: { id: 0, kind: 'party', code: 'NGO', name: 'Charities' } })
  page.unmount()
  page = await open('/account-rules')
  await press(page, 'Add category')
  await page.get('[name=category-code]').setValue('MILK')
  await page.get('[name=category-name]').setValue('Milk')
  await page.get('[name=category-tax-group]').setValue(2)
  await submit(page, 'Cancel')
  expect(lastSent()).toEqual({ address: 'POST item-categories', body: { id: 0, code: 'MILK', name: 'Milk', taxGroupId: 2 } })
})

test('adds an account rule with only what fits', async () => {
  answers['POST companies/5/account-rules'] = {}
  const page = await open('/account-rules')
  expect(rows(page, 0)).toEqual([['Income', 'All', 'All', 'Bread', 'All', '0', '4100 Export'], ['Income', 'All', 'All', 'All', 'All', '0', '4000 Sales']])
  await press(page, 'Add account rule')
  const options = (name: string) => page.get(`form [name=${name}]`).findAll('option').map((o) => o.text())
  expect([options('account'), options('document'), options('group')]).toEqual([['4000 Sales', '4100 Export'], ['All', 'Sales invoice'], ['All', 'Shops']])
  await page.get('[name=group]').setValue(1)
  await page.get('[name=role]').setValue('cost')
  expect([options('account'), options('document'), options('group')]).toEqual([['6100 Rent'], ['All', 'Purchase invoice'], ['All']])
  await page.get('form [name=account]').setValue(3)
  await page.get('form [name=value]').setValue(31)
  await submit(page, 'Cancel')
  expect(lastSent()?.body).toEqual({ ...rule, id: 0, role: 'cost', valueId: 31, accountId: 3 })
})

test('tries the rules', async () => {
  answers['POST companies/5/try-rules'] = { body: { lines: [
    { accountName: '4100 Export', party: '', amount: '-1000', why: 'Income for Bread', values: [] }, { accountName: '1100 Customers', party: 'C1 Amina Stores', amount: '1000', why: 'The group Shops', values: [] },
  ] } }
  const page = await open('/account-rules')
  await page.get('#try-party').setValue('amina')
  await page.get('#try-party').trigger('change')
  await page.get('[name=try-category-0]').setValue(7)
  await page.get('[name=try-BRANCH-0]').setValue(32)
  await submit(page, 'Show what it posts')
  expect(lastSent()?.body).toMatchObject({ document: 'sales_invoice', partyId: 6, included: false, lines: [{ categoryId: 7, amount: '1000.00', valueIds: [32] }] })
  expect(page.findAll('table').at(-1)!.findAll('tbody tr').map((r) => r.findAll('td').map((c) => c.text()))).toEqual([
    ['4100 Export', '', '1,000.00', 'Income for Bread'], ['1100 CustomersC1 Amina Stores', '1,000.00', '', 'The group Shops']])
  await page.get('[name=try-amount-0]').setValue('5') // the old result no longer fits
  expect(page.text()).not.toContain('The group Shops')
})

test('someone who only sees accounts, or manages one company, gets fewer buttons', async () => {
  const limited = (permissions: string[]) => { answers['GET me'] = { body: { ...me, permissions: [], companies: [{ ...me.companies[0], permissions }] } } }
  const buttons = async (address: string) => {
    const page = await open(address)
    const names = page.findAll('main button').map((b) => b.text())
    page.unmount()
    return names
  }
  limited(['accounts.view'])
  expect(await buttons('/tax')).toEqual([])
  expect(await buttons('/account-rules')).toEqual(['Add line', 'Show what it posts'])
  limited(['accounts.view', 'posting.manage'])
  expect(await buttons('/tax')).not.toContain('Add tax group')
  expect(await buttons('/tax')).toContain('Add tax rule')
  expect(await buttons('/account-rules')).not.toContain('Add category')
})

test('a customer gets a tax group', async () => {
  answers['GET companies/5/sub-balances'] = { body: [] }
  answers['PUT companies/5/sub-accounts/6'] = {}
  let page = await open('/customers')
  await press(page, 'Change Amina Stores')
  expect(page.get('[name=tax-group]').findAll('option').map((o) => o.text())).toEqual(['None', 'Abroad'])
  await page.get('[name=tax-group]').setValue(1)
  await submit(page, 'Cancel')
  expect(lastSent()?.body).toMatchObject({ id: 6, taxGroupId: 1 })
  page.unmount()
  page = await open('/bank-accounts')
  expect(page.text()).toContain('Bank accounts')
  expect(page.find('[name=tax-group]').exists()).toBe(false)
})

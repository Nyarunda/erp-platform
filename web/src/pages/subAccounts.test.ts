import { flushPromises } from '@vue/test-utils'
import { beforeEach, expect, test } from 'vitest'
import type { Account } from '../api'
import { answers, me, noSubs, open, press, sent, subs } from '../testing'

const account = { parentId: null, group: false, categoryId: 1, type: 'general', currency: null, active: true, control: false, keptFor: '' }
const accounts: Account[] = [
  { ...account, id: 1, code: '1010', name: 'Main bank', type: 'bank' },
  { ...account, id: 2, code: '1020', name: 'Dollar bank', type: 'bank', currency: 'USD', keptFor: 'bank' },
  { ...account, id: 3, code: '1100', name: 'Trade debtors', type: 'receivable', control: true, keptFor: 'customer' },
]
const lastSent = () => sent.findLast((s) => !s.address.startsWith('GET'))

beforeEach(() => {
  answers['GET companies/5/sub-accounts'] = { body: subs }
  answers['GET companies/5/sub-balances'] = { body: [{ id: 6, balance: '1250.5' }, { id: 8, balance: '-3' }] }
  answers['GET companies/5/accounts'] = { body: accounts }
  answers['GET dimensions'] = { body: [] }
  answers['GET companies/5/journal-templates'] = { body: [] }
  answers['GET companies/5/posting-rules'] = { body: { balancing: null, journalLimit: null, todayIn: null, posted: false, rules: [] } }
})

test('lists customers with their balances, and adds one', async () => {
  answers['POST companies/5/sub-accounts'] = {}
  const page = await open('/customers')
  expect(page.get('h1').text()).toBe('Customers')
  expect(page.findAll('tbody tr').map((r) => r.findAll('td').slice(0, 3).map((c) => c.text()))).toEqual([
    ['C1 Amina Stores', 'Shops', '1,250.50 Dr'], ['C2 Juma Traders Switched off', 'Shops', '0.00'],
  ])
  expect(page.get('tbody a').attributes('href')).toBe('/ledger?company=5&sub=6&from=')
  await page.get('[name=search]').setValue('juma')
  expect(page.findAll('tbody tr')).toHaveLength(1)
  await press(page, 'Add customer')
  await page.get('[name=code]').setValue('C3')
  await page.get('[name=name]').setValue('New shop')
  await page.get('main form').trigger('submit')
  await flushPromises()
  expect(lastSent()).toEqual({ address: 'POST companies/5/sub-accounts', body: { id: 0, type: 'customer', groupId: 1, code: 'C3', name: 'New shop', active: true, taxGroupId: null } })
})

test('the menu leads from one type to the next', async () => {
  const page = await open('/bank-accounts')
  expect(page.get('tbody').text()).toContain('3.00 Cr')
  await page.get('a[href="/suppliers"]').trigger('click')
  await flushPromises()
  expect(page.get('h1').text()).toBe('Suppliers')
  expect(page.text()).toContain('First add a group')
})

test('someone who may only look gets no buttons and no balances', async () => {
  answers['GET me'] = { body: { ...me, permissions: ['accounts.view'], companies: [{ ...me.companies[0]!, permissions: ['accounts.view'] }] } }
  delete answers['GET companies/5/sub-balances']
  const page = await open('/customers')
  expect(page.get('tbody').text()).toContain('Amina Stores')
  expect(page.text()).not.toContain('Balance')
  expect(page.findAll('main button')).toHaveLength(0)
})

test('a group offers only ledger accounts that fit its type', async () => {
  answers['POST companies/5/posting-groups'] = {}
  answers['GET companies/5/sub-accounts'] = { body: { ...subs, groups: [] } }
  const page = await open('/finance-setup')
  expect(page.text()).toContain('There are no groups yet')
  await press(page, 'Add group')
  const offered = () => page.findAll('[name=group-account] option').map((o) => o.text())
  expect(offered()).toEqual(['1100 Trade debtors'])
  await page.get('[name=group-type]').setValue('supplier')
  expect(offered()).toEqual([])
  expect(page.text()).toContain('First add an account of the type payable')
  await page.get('[name=group-type]').setValue('bank')
  expect(offered()).toEqual(['1010 Main bank', '1020 Dollar bank'])
  await page.get('[name=group-name]').setValue('Main')
  await page.get('[name=group-account]').setValue(1)
  answers['GET companies/5/sub-accounts'] = { body: noSubs }
  await page.get('[aria-labelledby=groups] form').trigger('submit')
  await flushPromises()
  expect(lastSent()?.body).toEqual({ id: 0, type: 'bank', name: 'Main', accountId: 1 })
})

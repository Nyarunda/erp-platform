import { flushPromises } from '@vue/test-utils'
import { beforeEach, expect, test } from 'vitest'
import type { Account, Category } from '../api'
import { answers, branches, me, open, press, sent, type Page } from '../testing'
import { inOrder, outside } from '../tree'

const category = { parentId: null, cashFlowClass: null, ifrs18Class: null }
const categories: Category[] = [
  { ...category, id: 1, code: 'ASSETS', name: 'Assets', kind: 'asset' },
  { ...category, id: 2, code: 'DEBTS', name: 'Debts', kind: 'liability' },
]
const account = { parentId: null, group: false, categoryId: 1, type: 'general', currency: null, active: true, control: false, keptFor: '' }
const accounts: Account[] = [
  { ...account, id: 11, code: '1000', name: 'Current assets', group: true },
  { ...account, id: 12, code: '1010', name: 'Main bank', parentId: 11, type: 'bank', currency: 'USD' },
  { ...account, id: 13, code: '1500', name: 'Other assets', group: true },
  { ...account, id: 14, code: '2000', name: 'Debts', categoryId: 2, group: true },
]
const branch = { id: 3, code: 'BRANCH', name: 'Branch', column: 1, companyIds: [5], values: branches }

beforeEach(() => {
  answers['GET dimension-combinations'] = { body: [] }
})

const submit = async (page: Page) => {
  await page.get('main form').trigger('submit')
  await flushPromises()
}
const options = (page: Page, name: string) => page.findAll(`[name=${name}] option`).map((o) => o.text().trim())
const bodyOf = (address: string) => sent.find((s) => s.address === address)?.body

test('puts a tree in order and knows what is inside a row', () => {
  const rows = [
    { id: 1, parentId: 3 },
    { id: 2, parentId: null },
    { id: 3, parentId: null },
    { id: 4, parentId: 1 },
  ]
  expect(inOrder(rows).map(({ row, depth }) => [row.id, depth])).toEqual([[2, 0], [3, 0], [1, 1], [4, 2]])
  expect(outside(rows, 3).map((r) => r.id)).toEqual([2])
})

test('adds an account and offers only what fits its category', async () => {
  answers['GET categories'] = { body: categories }
  answers['GET companies/5/accounts'] = { body: accounts }
  answers['POST companies/5/accounts'] = {}
  const page = await open('/accounts')
  expect(page.findAll('tbody tr').map((r) => r.get('td').text())).toEqual(['1000 Current assets', '1010 Main bank', '1500 Other assets', '2000 Debts'])

  await press(page, 'Add account')
  await page.get('[name=code]').setValue('1020')
  await page.get('[name=name]').setValue('Second bank')
  await page.get('[name=type]').setValue('bank')
  await page.get('[name=parent]').setValue(11)
  expect(options(page, 'parent')).toEqual(['No group', '1000 Current assets', '1500 Other assets'])
  await submit(page)
  expect(bodyOf('POST companies/5/accounts')).toMatchObject({ code: '1020', categoryId: 1, type: 'bank', parentId: 11, currency: null })

  await press(page, 'Add account')
  await page.get('[name=type]').setValue('receivable')
  await page.get('[name=category]').setValue(2)
  expect(options(page, 'type')).toEqual(['General', 'Bank', 'Payable', 'Goods received not invoiced', 'Tax'])
  expect((page.get('[name=type]').element as HTMLSelectElement).value).toBe('general')
})

test('moves an account to another group', async () => {
  answers['GET categories'] = { body: categories }
  answers['GET companies/5/accounts'] = { body: accounts }
  answers['PUT companies/5/accounts/12'] = {}
  const page = await open('/accounts')
  await press(page, 'Change Main bank')
  await page.get('[name=parent]').setValue(13)
  await submit(page)
  expect(bodyOf('PUT companies/5/accounts/12')).toMatchObject({ parentId: 13, currency: 'USD', type: 'bank' })
})

test('adds a dimension and a value inside a group', async () => {
  answers['GET dimensions'] = { body: [branch] }
  answers['POST dimensions'] = {}
  answers['POST dimension-values'] = {}
  const page = await open('/dimensions')
  await press(page, 'Add dimension')
  await page.get('[name=code]').setValue('PRODUCT')
  await page.get('[name=name]').setValue('Product')
  await submit(page)
  expect(bodyOf('POST dimensions')).toMatchObject({ code: 'PRODUCT', column: 2, companyIds: [5] })

  await press(page, 'Add value to Branch')
  expect(options(page, 'parent')).toEqual(['No group', 'COAST Coast'])
  await page.get('[name=code]').setValue('MLD')
  await page.get('[name=name]').setValue('Malindi')
  await page.get('[name=parent]').setValue(31)
  await submit(page)
  expect(bodyOf('POST dimension-values')).toMatchObject({ dimensionId: 3, code: 'MLD', parentId: 31, group: false, active: true })
})

test('starts with branch and activity', async () => {
  answers['GET dimensions'] = { body: [] }
  answers['POST dimensions'] = {}
  const page = await open('/dimensions')
  await press(page, 'Start with branch and activity')
  expect(sent.filter((s) => s.address === 'POST dimensions').map((s) => s.body)).toMatchObject([
    { code: 'BRANCH', column: 1, companyIds: [5] }, { code: 'ACTIVITY', column: 2, companyIds: [5] },
  ])
})

test('changes which dimensions show, and what cannot be used together', async () => {
  const product = { id: 4, code: 'PRODUCT', name: 'Product', column: 2, companyIds: [5], values: [{ ...branches[2]!, id: 41, dimensionId: 4, code: 'LOANS', name: 'Loans' }] }
  answers['GET dimensions'] = { body: [branch, product] }
  answers['GET dimension-combinations'] = { body: [{ id: 7, firstDimensionId: 3, firstValueId: 31, secondDimensionId: 4, secondValueId: null }] }
  answers['PUT dimensions/4'] = {}
  answers['POST dimension-combinations'] = {}
  answers['DELETE dimension-combinations/7'] = {}
  const page = await open('/dimensions')
  await press(page, 'Change Product')
  await page.get('[name=column]').setValue('')
  await submit(page)
  expect(bodyOf('PUT dimensions/4')).toMatchObject({ column: null })

  await press(page, 'Add combination')
  await page.get('[name=value1]').setValue(33)
  await page.get('[name=value2]').setValue(41)
  await submit(page)
  expect(bodyOf('POST dimension-combinations')).toEqual({ firstDimensionId: 3, firstValueId: 33, secondDimensionId: 4, secondValueId: 41 })
  await press(page, 'Remove Branch Coast and everything in it with any Product')
  await press(page, 'Remove')
  expect(sent.some((s) => s.address === 'DELETE dimension-combinations/7')).toBe(true)
})

test('removes a category only after a second press', async () => {
  answers['GET categories'] = { body: categories }
  answers['DELETE categories/2'] = { status: 422, body: { error: 'Some accounts use this category.' } }
  const page = await open('/categories')
  await press(page, 'Remove Debts')
  expect(sent.some((s) => s.address.startsWith('DELETE'))).toBe(false)
  await press(page, 'Remove')
  expect(page.get('[role=alert] p').text()).toBe('Some accounts use this category.')
})

test('a limited user sees the pages without the buttons', async () => {
  answers['GET me'] = { body: { ...me, permissions: [], companies: [{ ...me.companies[0], permissions: ['accounts.view'] }] } }
  answers['GET dimensions'] = { body: [{ ...branch, values: branches.slice(0, 1) }] }
  answers['GET categories'] = { body: categories }
  answers['GET companies/5/accounts'] = { body: accounts }
  const page = await open('/dimensions')
  expect(page.findAll('nav a').map((a) => a.text())).toEqual(['Home', 'Approvals', 'Substitutes', 'Customers', 'Suppliers', 'Bank accounts', 'Accounts', 'Categories', 'Dimensions', 'Finance setup'])
  for (const name of ['Dimensions', 'Categories', 'Accounts']) {
    await page.findAll('nav a').find((a) => a.text() === name)!.trigger('click')
    await flushPromises()
    expect(page.findAll('main tbody tr').length).toBeGreaterThan(0)
    expect(page.findAll('main button')).toHaveLength(0)
  }
})

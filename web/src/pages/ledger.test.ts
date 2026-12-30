import { flushPromises } from '@vue/test-utils'
import { beforeEach, expect, test, vi } from 'vitest'
import type { Account, BalanceRow, FiscalYear, Ledger, LedgerLine, TrialBalance } from '../api'
import { balanceText } from '../journals'
import { dayBefore, yearToDate } from '../periods'
import { router } from '../router'
import { answers, branches, me, open, press, sent, type Page } from '../testing'

const account = { parentId: null, group: false, categoryId: 1, type: 'general', currency: null, active: true, control: false, keptFor: '' }
const accounts: Account[] = [
  { ...account, id: 1, code: '1000', name: 'Money', group: true },
  { ...account, id: 2, code: '1010', name: 'Bank', parentId: 1 },
  { ...account, id: 6, code: '6100', name: 'Rent' },
]
const period = (id: number, starts: string, ends: string) => ({ id, number: id, starts, ends, status: 'open' })
const years: FiscalYear[] = [
  { id: 1, starts: '2025-12-01', ends: '2025-12-31', periods: [period(1, '2025-12-01', '2025-12-31')] },
  { id: 2, starts: '2026-01-01', ends: '2026-03-31', periods: [period(1, '2026-01-01', '2026-01-31'), period(2, '2026-02-01', '2026-02-28'), period(3, '2026-03-01', '2026-03-31')] },
]

const nil = { debit: '0', credit: '0' }
const row: BalanceRow = { id: 2, code: '1010', name: 'Bank', parentId: 1, group: false, opening: { debit: '0', credit: '100' }, movement: { debit: '500', credit: '30' }, closing: { debit: '370', credit: '0' } }
const balance: TrialBalance = {
  rows: [{ ...row, id: 1, code: '1000', name: 'Money', parentId: null, group: true }, row, { ...row, id: 6, code: '6100', name: 'Rent', parentId: null, opening: { debit: '100', credit: '0' }, movement: { debit: '30', credit: '500' }, closing: { debit: '0', credit: '370' } }],
  total: { opening: { debit: '100', credit: '100' }, movement: { debit: '530', credit: '530' }, closing: { debit: '370', credit: '370' } },
  complete: true,
}
const line: LedgerLine = {
  batchId: 9, line: 2, date: '2026-02-05', document: 'JV-00001', journal: true, reference: 'R1', description: 'Rent', note: 'Shop', account: '1010 Bank', sub: '',
  values: [{ id: 32, dimension: 'Branch', column: 1, code: 'MSA', name: 'Mombasa' }], debit: '0', credit: '30', balance: { debit: '0', credit: '130' }, currency: 'KES', currencyAmount: '-30',
}
const ledger: Ledger = { sub: null, figure: '', opening: row.opening, movement: row.movement, closing: row.closing, lines: [line], next: '', complete: true }

/** Answers one of the reports, whatever is asked for. */
const report = (query: string, body: unknown) => (answers[`GET companies/5/${query}`] = { body })
const february = 'from=2026-02-01&to=2026-02-28'

beforeEach(() => {
  vi.useFakeTimers({ now: new Date(2026, 1, 10), toFake: ['Date'] })
  answers['GET companies/5/years'] = { body: years }
  answers['GET companies/5/accounts'] = { body: accounts }
  answers['GET dimensions'] = { body: [{ id: 3, code: 'BRANCH', name: 'Branch', column: 1, companyIds: [5], values: branches }] }
  report('trial-balance?from=2026-01-01&to=2026-02-28', balance)
  report(`trial-balance?${february}`, balance)
  report(`ledger?${february}&account=2`, ledger)
})

const cells = (page: Page, rowNumber: number) => page.findAll('tbody tr')[rowNumber]!.findAll('td').map((c) => c.text())
const amount = (page: Page, label: string) => page.get(`a[aria-label^="${label}"]`)
const lastRead = () => sent.at(-1)!.address

test('finds the year up to today', () => {
  expect(yearToDate(years, '2026-02-10')).toEqual({ from: '2026-01-01', to: '2026-02-28' })
  expect(yearToDate(years, '2028-01-01')).toEqual({ from: '2026-01-01', to: '2026-03-31' }) // the last year
  expect(yearToDate([], '2026-02-10')).toEqual({ from: '', to: '2026-02-10' })
  expect(dayBefore('2026-03-01')).toBe('2026-02-28')
  expect([balanceText({ debit: '1250.5', credit: '0' }), balanceText({ debit: '0', credit: '3' }), balanceText(nil)]).toEqual(['1,250.50 Dr', '3.00 Cr', '0.00'])
})

test('shows balances in a tree, with totals', async () => {
  const page = await open('/trial-balance')
  expect(cells(page, 1)).toEqual(['1010 Bank', '', '100.00', '500.00', '30.00', '370.00', ''])
  expect(page.findAll('tfoot td').map((c) => c.text())).toEqual(['Total of the accounts', '100.00', '100.00', '530.00', '530.00', '370.00', '370.00'])
  expect(page.text()).not.toContain('differ')
})

test('an amount opens its lines, and back returns to the same months', async () => {
  report('ledger?from=&to=2026-01-31&account=1', { ...ledger, opening: nil })
  const page = await open(`/trial-balance?company=5&${february}`)
  expect(amount(page, 'Money, opening balance').attributes('href')).toBe('/ledger?company=5&account=1&from=&to=2026-01-31')
  expect(amount(page, 'Bank, closing balance').attributes('href')).toBe(`/ledger?company=5&account=2&${february}`)
  expect(amount(page, 'Bank, movement, debit').attributes('href')).toBe(`/ledger?company=5&account=2&${february}`)
  await amount(page, 'Bank, closing balance').trigger('click')
  await flushPromises()
  expect(page.get('h1').text()).toBe('Ledger: 1010 Bank')
  expect(cells(page, 0)).toEqual(['1 Feb 2026', 'Opening balance Show the lines before', '100.00 Cr'])
  expect(cells(page, 1)).toEqual(['5 Feb 2026', 'JV-00001', 'RentShop · R1', 'Mombasa', '', '30.00', '130.00 Cr'])
  expect(cells(page, 2)).toEqual(['28 Feb 2026', 'Closing balance', '500.00', '30.00', '370.00 Dr'])
  expect(page.get('a[href="/journals/9?company=5"]').text()).toBe('JV-00001')
  router.back()
  await vi.waitFor(() => expect(page.get('h1').text()).toBe('Trial balance'))
  await flushPromises()
  expect((page.get('[name=from]').element as HTMLSelectElement).value).toBe('2026-02-01')
})

test('chooses months and a branch, and keeps the range in order', async () => {
  const page = await open('/trial-balance')
  report('trial-balance?from=2026-03-01&to=2026-03-31', balance)
  await page.get('[name=from]').setValue('2026-03-01')
  await flushPromises()
  expect(lastRead()).toBe('GET companies/5/trial-balance?from=2026-03-01&to=2026-03-31')
  report('trial-balance?from=2026-03-01&to=2026-03-31&value=31', { ...balance, total: { ...balance.total, closing: { debit: '370', credit: '0' } } })
  await page.get('[name=value]').setValue(31)
  await flushPromises()
  expect(page.text()).toContain('Debits and credits differ because this is only a part')
  expect(amount(page, 'Bank, closing balance').attributes('href')).toContain('value=31')
})

test('reads on from the last line', async () => {
  report(`ledger?${february}&account=2`, { ...ledger, next: '2026-02-05 9 2' })
  report(`ledger?${february}&account=2&after=2026-02-05+9+2`, { ...ledger, lines: [{ ...line, batchId: 10, document: 'JV-00002' }] })
  const page = await open(`/ledger?company=5&account=2&${february}`)
  expect(page.text()).not.toContain('28 Feb 2026')
  await press(page, 'Show the next lines')
  expect(page.findAll('tbody tr')).toHaveLength(4)
  expect(cells(page, 2)[1]).toBe('JV-00002')
  expect(page.findAll('button').some((b) => b.text() === 'Show the next lines')).toBe(false)
})

test('looks up any account between any dates', async () => {
  const page = await open('/ledger')
  expect(page.text()).toContain('Choose an account to see its lines')
  report('ledger?from=2026-01-15&to=2026-02-28&account=1', { ...ledger, lines: [{ ...line, currency: 'USD', currencyAmount: '-2' }] })
  await page.get('[name=account]').setValue('money')
  await page.get('[name=account]').trigger('change')
  await page.get('[name=from]').setValue('2026-01-15')
  await page.get('main form').trigger('submit')
  await flushPromises()
  expect(page.get('h1').text()).toBe('Ledger: 1000 Money')
  expect(cells(page, 1)).toContain('1010 Bank') // a group names the account of each line
  expect(page.text()).toContain('USD 2.00')
  const before = sent.length
  await page.get('main form').trigger('submit') // the same again reads it again
  await flushPromises()
  expect(sent).toHaveLength(before + 1)
})

test('someone with a part of the books is told', async () => {
  report('trial-balance?from=2026-01-01&to=2026-02-28', { ...balance, complete: false })
  expect((await open('/trial-balance')).text()).toContain('Your access is limited')
})

test('someone who may not see journals gets no links to them', async () => {
  answers['GET me'] = { body: { ...me, permissions: [], companies: [{ ...me.companies[0], permissions: ['ledger.view', 'accounts.view', 'periods.view'] }] } }
  report(`ledger?${february}&account=2`, { ...ledger, complete: false })
  const page = await open(`/ledger?company=5&account=2&${february}`)
  expect(page.text()).toContain('Your access is limited')
  expect(page.text()).toContain('JV-00001')
  expect(page.find('a[href^="/journals"]').exists()).toBe(false)
})

test('says when there is no fiscal year', async () => {
  answers['GET companies/5/years'] = { body: [] }
  const page = await open('/trial-balance')
  expect(page.text()).toContain('no fiscal year yet')
  expect(sent.some((s) => s.address.includes('trial-balance'))).toBe(false)
})

test('says when nothing is posted', async () => {
  report('trial-balance?from=2026-01-01&to=2026-02-28', { rows: [], total: { opening: nil, movement: nil, closing: nil }, complete: true })
  expect((await open('/trial-balance')).text()).toContain('Nothing is posted up to 28 Feb 2026')
})

test('shows the lines of one customer, and leaves it for another account', async () => {
  const one = { ...ledger, sub: { typeName: 'Customer', name: 'C1 Amina Stores', accountId: 2 }, next: '2026-02-05 9 2' }
  report(`ledger?${february}&sub=6`, one)
  report(`ledger?${february}&sub=6&after=2026-02-05+9+2`, { ...one, next: '' })
  const page = await open(`/ledger?company=5&sub=6&${february}`)
  expect(page.get('h1').text()).toBe('Ledger: C1 Amina Stores')
  expect(page.text()).toContain('Only this customer')
  await press(page, 'Show the next lines')
  expect(lastRead()).toBe(`GET companies/5/ledger?${february}&sub=6&after=2026-02-05+9+2`)
  await page.get('main form').trigger('submit') // the same account keeps the customer
  await flushPromises()
  expect(lastRead()).toBe(`GET companies/5/ledger?${february}&sub=6`)
  await page.findAll('a').find((a) => a.text() === 'Show the whole account')!.trigger('click')
  await flushPromises()
  expect(lastRead()).toBe(`GET companies/5/ledger?${february}&account=2`)
  expect(page.get('h1').text()).toBe('Ledger: 1010 Bank')
})

import { flushPromises } from '@vue/test-utils'
import { strFromU8, unzipSync } from 'fflate'
import { beforeEach, expect, test, vi } from 'vitest'
import type { Category, Definition, FiscalYear, Report, ReportRow, Statement, StatementColumn, StatementLine } from '../api'
import { figure, hasCents, isProven, linesBehind, sheetsOf } from '../statements'
import { router } from '../router'
import { answers, branches, me, open, press, sent, type Page } from '../testing'
import { readWorkbook, writeWorkbook } from '../workbook'

const period = (id: number, starts: string, ends: string) => ({ id, number: id, starts, ends, status: 'open' })
const years: FiscalYear[] = [{ id: 2, starts: '2026-01-01', ends: '2026-02-28', periods: [period(1, '2026-01-01', '2026-01-31'), period(2, '2026-02-01', '2026-02-28')] }]
const version = (n: number, status: string, savedBy = '') => ({ version: n, status, savedAt: '2026-02-01T08:00:00Z', savedBy })
const reports: Report[] = [
  { id: 1, name: 'Balance sheet', statement: 'balance', standard: true, versions: [version(1, 'active')] },
  { id: 2, name: 'Income statement', statement: 'income', standard: true, versions: [version(1, 'active')] },
  { id: 7, name: 'Lending result', statement: 'income', standard: false, versions: [version(3, 'draft', 'Asha'), version(2, 'active', 'Asha'), version(1, 'retired', 'Asha')] },
]
const column = (code: string, label: string, from: string, to: string): StatementColumn => ({ code, label, from, to, yearStarts: '2026-01-01', calculated: false, percent: false, blank: false })
const line: StatementLine = { row: 'ASSETS', label: 'Bank', depth: 1, style: '', measure: 'closing', category: 4, own: false, percent: false, cells: [['-1250', '40']] }
const statement: Statement = {
  definition: { id: 1, name: 'Balance sheet', statement: 'balance', version: 1, status: 'active' }, problems: [],
  columns: [column('NOW', '28 Feb 2026', '2026-02-01', '2026-02-28'), column('BEFORE', '31 Jan 2026', '2026-01-01', '2026-01-31')],
  parts: [{ name: '', valueIds: [], without: null }],
  lines: [
    { ...line, row: 'H', label: 'Assets', style: 'heading', measure: '', depth: 0, cells: [[null, null]] },
    line,
    { ...line, label: 'Loans', category: 5, cells: [['0', null]] },
    { ...line, row: 'TOTAL', label: 'Total assets', style: 'total', measure: '', category: null, depth: 0, cells: [['-1250', '40']] },
  ],
  differences: [['0', '0']], closed: true, complete: true, compares: ['previous', 'last_year'],
}
const say = (query: string, body: unknown) => (answers[`GET companies/5/statement?${query}`] = { body })
const february = 'report=1&to=2026-02-28'

beforeEach(() => {
  vi.useFakeTimers({ now: new Date(2026, 1, 10), toFake: ['Date'] })
  answers['GET companies/5/years'] = { body: years }
  answers['GET dimensions'] = { body: [{ id: 3, code: 'BRANCH', name: 'Branch', column: 1, companyIds: [5], values: branches }] }
  answers['GET reports'] = { body: reports }
  say(february, statement)
})

const rows = (page: Page) => page.findAll('tbody tr').map((r) => r.findAll('th, td').map((c) => c.text()))
const lastRead = () => sent.at(-1)!.address
const pick = async (page: Page, name: string, value: string | number) => {
  await page.get(`main [name=${name}]`).setValue(value)
  await flushPromises()
}

test('writes amounts as a statement does', () => {
  expect(['1250.5', '-1250.5', '0', null].map((t) => figure(t, true))).toEqual(['1,250.50', '(1,250.50)', '–', ''])
  expect(['1250', '-0.4', '30.61'].map((t, i) => figure(t, false, i > 0))).toEqual(['1,250', '(0.40%)', '30.61%'])
  expect(hasCents(statement)).toBe(false)
  expect(hasCents({ ...statement, lines: [{ ...line, cells: [['0.5', null]] }] })).toBe(true)
  expect(hasCents({ ...statement, lines: [{ ...line, percent: true, cells: [['0.5', null]] }] })).toBe(false)
  expect([isProven(statement), isProven({ ...statement, differences: [['0', '-1']] })]).toEqual([true, false])
})

test('asks for the lines of each kind of amount', () => {
  const part = { name: 'Coast', valueIds: [31, 40], without: 3 }
  const ask = (measure: string) => {
    const q = linesBehind(statement, { ...line, measure }, part, statement.columns[0]!)!
    return [q.from, q.to]
  }
  expect(ask('movement')).toEqual(['2026-02-01', '2026-02-28'])
  expect(ask('closing')).toEqual(['', '2026-02-28'])
  expect(ask('opening')).toEqual(['', '2026-01-31'])
  expect(ask('this_year')).toEqual(['2026-01-01', '2026-02-28'])
  expect(ask('earlier_years')).toEqual(['', '2025-12-31'])
  expect(linesBehind(statement, line, part, statement.columns[0]!)).toEqual({ report: '1', version: '1', row: 'ASSETS', category: '4', own: 'false', from: '', to: '2026-02-28', value: ['31', '40'], without: '3' })
  expect(linesBehind(statement, statement.lines[3]!, part, statement.columns[0]!)).toBeUndefined()
  expect(linesBehind(statement, line, part, { ...statement.columns[0]!, calculated: true })).toBeUndefined()
})

test('shows the statement of this month, and a figure opens its lines', async () => {
  const page = await open('/statements')
  expect(page.get('h1').text()).toBe('Balance sheet')
  expect(page.findAll('thead th').map((c) => c.text())).toEqual(['Line', '28 Feb 2026', '31 Jan 2026'])
  expect(rows(page)).toEqual([['Assets'], ['Bank', '(1,250)', '40'], ['Loans', '–', ''], ['Total assets', '(1,250)', '40']])
  expect(page.findAll('.badge').map((b) => b.text())).toEqual(['Balances', 'No account missing', 'Amounts in KES'])
  const links = page.findAll('tbody a')
  expect(links).toHaveLength(2) // a total and a nil have no lines of their own
  answers['GET companies/5/accounts'] = { body: [] }
  answers['GET companies/5/ledger?from=&to=2026-02-28&report=1&version=1&row=ASSETS&category=4&own=false'] = {
    body: { sub: null, figure: 'Balance sheet: Bank', opening: { debit: '0', credit: '0' }, movement: { debit: '0', credit: '1250' }, closing: { debit: '0', credit: '1250' }, lines: [], next: '', complete: true },
  }
  await links[0]!.trigger('click')
  await flushPromises()
  expect(page.get('h1').text()).toBe('Ledger: Balance sheet: Bank')
  expect(page.text()).toContain('Back to the statement')
  router.back()
  await vi.waitFor(() => expect(page.get('h1').text()).toBe('Balance sheet'))
})

test('the ledger keeps a figure for other dates, and leaves it for an account', async () => {
  const nil = { debit: '0', credit: '0' }
  const ledger = { sub: null, figure: 'Balance sheet: Bank', opening: nil, movement: nil, closing: nil, lines: [], next: '', complete: true }
  answers['GET companies/5/accounts'] = { body: [{ id: 2, code: '1010', name: 'Bank', parentId: null, group: false }] }
  answers['GET companies/5/ledger?from=&to=2026-02-28&value=32&value=33&report=1&row=ASSETS&without=3'] = { body: ledger }
  answers['GET companies/5/ledger?from=2026-02-01&to=2026-02-28&value=32&value=33&report=1&row=ASSETS&without=3'] = { body: ledger }
  answers['GET companies/5/ledger?from=2026-02-01&to=2026-02-28&value=32&account=2'] = { body: { ...ledger, figure: '' } }
  const page = await open('/ledger?company=5&report=1&row=ASSETS&from=&to=2026-02-28&value=32&value=33&without=3')
  expect(page.text()).toContain('Only for Mombasa, Nairobi. Only lines without a value for Branch.')
  await page.get('[name=from]').setValue('2026-02-01')
  await page.get('main form').trigger('submit')
  await flushPromises()
  expect(lastRead()).toContain('from=2026-02-01&to=2026-02-28&value=32&value=33&report=1')
  await page.get('[name=account]').setValue('1010')
  await page.get('[name=account]').trigger('change')
  await page.get('main form').trigger('submit')
  await flushPromises()
  expect(lastRead()).toBe('GET companies/5/ledger?from=2026-02-01&to=2026-02-28&value=32&account=2')
  expect(page.get('h1').text()).toBe('Ledger: 1010 Bank')
})

test('compares, splits and limits, and keeps it in the address', async () => {
  const page = await open('/statements')
  expect(page.findAll('[name=compare] option').map((o) => o.text())).toEqual(['As the statement is set up', 'Nothing', 'The period before', 'The end of last year'])
  expect(page.findAll('[name=split] option').map((o) => o.text())).toEqual(['No split', 'Branch, top level', 'Branch, level 2'])
  say(`${february}&compare=last_year`, statement)
  await pick(page, 'compare', 'last_year')
  const split: Statement = {
    ...statement,
    parts: [{ name: '', valueIds: [], without: null }, { name: 'Coast', valueIds: [31], without: null }, { name: 'Not set', valueIds: [], without: 3 }],
    lines: [{ ...line, cells: [['30', '3'], ['20', '2'], ['10', '1']] }], differences: [['0', '0'], ['0', '0'], ['0', '0']],
  }
  say(`${february}&compare=last_year&split=3%3A1`, split)
  await pick(page, 'split', '3:1')
  expect(page.findAll('thead th').map((c) => c.text())).toEqual(['Line', 'Total', 'Coast', 'Not set'])
  expect(rows(page)).toEqual([['Bank', '30', '20', '10']])
  await pick(page, 'show', 'BEFORE')
  expect(rows(page)).toEqual([['Bank', '3', '2', '1']])
  say(`${february}&compare=last_year&split=3%3A1&value=32`, split)
  await pick(page, 'value', 32)
  say(`${february}&compare=last_year&split=3%3A1&value=32&value=33`, { ...split, differences: [['5', null], ['0', null], ['0', null]] })
  await pick(page, 'value', 33)
  expect(router.currentRoute.value.query).toMatchObject({ report: '1', to: '2026-02-28', compare: 'last_year', split: '3:1', value: ['32', '33'], show: 'BEFORE' })
  expect(page.text()).toContain('Only for Mombasa, Nairobi.')
  expect(page.text()).toContain('only a part of the books')
  say(`${february}&compare=last_year&split=3%3A1&value=33`, split)
  await press(page, 'Leave out Mombasa')
  expect(lastRead()).toBe(`GET companies/5/statement?${february}&compare=last_year&split=3%3A1&value=33`)
  say('report=2&to=2026-02-28&split=3%3A1&value=33', statement)
  await pick(page, 'report', 2) // another statement has other columns
  expect(lastRead()).toBe('GET companies/5/statement?report=2&to=2026-02-28&split=3%3A1&value=33')
})

test('an incomplete statement names the accounts and shows no figures', async () => {
  say(february, { ...statement, lines: [], differences: [], closed: false, problems: [{ text: 'These accounts are missing.', accounts: ['1500 Machines'] }] })
  const page = await open('/statements')
  expect(page.text()).toContain('These accounts are missing: 1500 Machines')
  expect(page.text()).toContain('Provisional: February 2026 is not closed')
  expect(page.find('table').exists()).toBe(false)
  expect(page.findAll('button').some((b) => b.text() === 'Excel')).toBe(false)
})

test('someone with only the statements gets no links to the ledger or the setup', async () => {
  answers['GET me'] = { body: { ...me, permissions: [], companies: [{ ...me.companies[0], permissions: ['reports.view'] }] } }
  say(february, { ...statement, complete: false })
  const page = await open('/statements')
  expect(page.text()).toContain('Your access is limited')
  expect(page.findAll('tbody a')).toHaveLength(0)
  expect(page.find('a[href="/statement-setup"]').exists()).toBe(false)
})

test('says when there is no fiscal year', async () => {
  answers['GET companies/5/years'] = { body: [] }
  expect((await open('/statements')).text()).toContain('no fiscal year yet')
  expect(sent.some((s) => s.address.includes('statement?'))).toBe(false)
})

test('the workbook has real numbers and a sheet for each part', () => {
  const split: Statement = { ...statement, parts: ['', 'A/B: <Coast> & "more" than thirty-one letters', 'a/b: <coast> & "more" than thirty-one signs'].map((name) => ({ name, valueIds: [], without: null })), lines: statement.lines.map((l) => ({ ...l, cells: [l.cells[0]!, l.cells[0]!, l.cells[0]!] })) }
  const file = writeWorkbook(sheetsOf(split, ['First & only', 'Up to February 2026, in KES'], ['Only for Coast.']))
  expect(readWorkbook(file).map((r) => r.cells)).toEqual([
    ['First & only'], ['Balance sheet: Total'], ['Up to February 2026, in KES'], ['Only for Coast.'], [], ['', '28 Feb 2026', '31 Jan 2026'],
    ['Assets'], ['Bank', '-1250', '40'], ['Loans', '0'], ['Total assets', '-1250', '40'],
  ])
  const parts = unzipSync(file)
  const names = [...strFromU8(parts['xl/workbook.xml']!).matchAll(/sheet name="([^"]*)"/g)].map((m) => m[1]!.replace(/&#(\d+);/g, (_, n) => String.fromCharCode(n)))
  expect(names).toEqual(['Total', 'A B  <Coast> & "more" than thir', 'a b  <coast> & "more" than th 2'])
  for (const [name, xml] of Object.entries(parts)) expect(new DOMParser().parseFromString(strFromU8(xml), 'application/xml').querySelector('parsererror'), name).toBeNull()
})

const row: ReportRow = { code: 'INCOME', label: 'Interest', type: 'accounts', categories: [], kinds: ['income'], cashFlow: [], measure: 'movement', reverse: true, split: false, memo: false, formula: '', percent: false, hidden: false, hideNil: false, style: '' }
const definition: Definition = {
  id: 7, name: 'Lending result', statement: 'income', standard: false, version: 2, status: 'active', revision: 1, problems: [],
  layout: { rows: [row, { ...row, code: 'RESULT', label: 'Result', type: 'formula', kinds: [], measure: '', reverse: false, formula: 'INCOME', style: 'total' }], columns: [{ code: 'NOW', label: '', period: 'year_to_date', formula: '', percent: false }], proof: { left: 'RESULT', right: 'INCOME' } },
}
const categories: Category[] = [{ id: 4, code: 'FEES', name: 'Fees', parentId: null, kind: 'income', cashFlowClass: 'operating', ifrs18Class: null }]

test('lists statements, and copies one', async () => {
  const page = await open('/statement-setup')
  expect(page.findAll('h3').map((h) => h.text())).toEqual(['Lending result In useHas a draft', 'Balance sheet In use', 'Income statement In use'])
  expect(page.get('a[aria-label="Change Lending result"]').attributes('href')).toBe('/statement-setup/7?version=3')
  answers['POST reports'] = { body: { id: 8, version: 1 } }
  answers['GET reports/8?version=1'] = { body: { ...definition, id: 8, name: 'Bank view', version: 1, status: 'draft' } }
  answers['GET categories'] = { body: categories }
  await press(page, 'Copy Balance sheet')
  await page.get('main [name=name]').setValue('Bank view')
  await page.get('main form').trigger('submit')
  await flushPromises()
  expect(sent.find((s) => s.address === 'POST reports')!.body).toEqual({ name: 'Bank view', reportId: 1, version: 1 })
  expect(page.get('h1').text()).toBe('Bank view Draft')
})

test('takes a statement out of use only after a second press', async () => {
  answers['POST reports/7/retire'] = {}
  const page = await open('/statement-setup')
  await press(page, 'Take Lending result out of use')
  expect(sent.some((s) => s.address === 'POST reports/7/retire')).toBe(false)
  await press(page, 'Take out of use')
  expect(sent.some((s) => s.address === 'POST reports/7/retire')).toBe(true)
  expect(page.text()).toContain('Lending result is out of use')
})

test('changes a statement, and puts it into use when it is complete', async () => {
  answers['GET reports/7?version=2'] = { body: definition }
  answers['GET categories'] = { body: categories }
  const page = await open('/statement-setup/7?version=2')
  expect(page.text()).toContain('it becomes a new draft')
  const addColumn = () => page.findAll('button').find((b) => b.text() === 'Add column')!
  for (let n = 1; n < 12; n++) await addColumn().trigger('click')
  expect(addColumn().attributes('disabled')).toBeDefined() // the server refuses a thirteenth
  for (let n = 12; n > 1; n--) await press(page, `Remove column ${n}`)
  await press(page, 'Change Interest')
  await press(page, 'Add row')
  await page.get('main [name=label]').setValue('Fees')
  await page.get('main [name=code]').setValue('FEES')
  await page.get('input[type=checkbox][value="4"]').setValue(true)
  await page.get('main [name=look]').setValue('hidden')
  let next: Definition | undefined
  answers['PUT reports/7'] = (body) => ({ body: (next = { ...definition, ...(body as { layout: Definition['layout'] }), version: 3, status: 'draft', revision: 1, problems: [{ text: 'These accounts are counted twice.', accounts: ['ONE: 4100 Fees'] }] }) })
  await page.get('main form').trigger('submit')
  await flushPromises()
  expect(sent.find((s) => s.address === 'PUT reports/7')!.body).toMatchObject({ name: 'Lending result', version: 2, revision: 1 })
  expect(next!.layout.rows[1]).toEqual({ ...row, code: 'FEES', label: 'Fees', kinds: [], categories: [4], reverse: false, hidden: true })
  expect(Object.keys(next!.layout.columns[0]!)).not.toContain('key')
  expect(router.currentRoute.value.query.version).toBe('3')
  expect(sent.filter((s) => s.address.startsWith('GET reports/7'))).toHaveLength(1) // the answer is shown, not read again
  expect(page.text()).toContain('counted twice: ONE: 4100 Fees')
  const use = () => page.findAll('button').find((b) => b.text() === 'Put into use')!
  expect(use().attributes('disabled')).toBeDefined()

  await press(page, 'Remove Fees')
  expect(page.text()).toContain('Not saved yet')
  answers['PUT reports/7'] = { body: { ...next!, revision: 2, problems: [], layout: definition.layout } }
  await page.get('main form').trigger('submit')
  await flushPromises()
  answers['POST reports/7/use'] = {}
  answers['GET reports/7?version=3'] = { body: { ...definition, version: 3 } }
  await use().trigger('click')
  await flushPromises()
  expect(sent.find((s) => s.address === 'POST reports/7/use')!.body).toEqual({ version: 3, revision: 2 })
  expect(page.get('h1').text()).toBe('Lending result In use')
})

test('a standard statement can only be looked at', async () => {
  answers['GET reports/1?version=1'] = { body: { ...definition, id: 1, name: 'Balance sheet', standard: true, version: 1 } }
  answers['GET categories'] = { body: categories }
  const page = await open('/statement-setup/1?version=1')
  expect(page.text()).toContain('Copy it to make changes')
  expect(page.findAll('main button')).toHaveLength(0)
  expect(page.get('main fieldset').attributes('disabled')).toBeDefined()
})

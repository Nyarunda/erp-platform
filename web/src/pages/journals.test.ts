import { flushPromises } from '@vue/test-utils'
import { strToU8, zipSync } from 'fflate'
import { beforeEach, expect, test, vi } from 'vitest'
import type { Account, DimensionRule, Entry, Journal, PostingRules, TaxCode } from '../api'
import { dayName, money, plain, ruleFor, shown, toUnits } from '../journals'
import { router } from '../router'
import { answers, branches, me, open, press, sent, subs, type Page } from '../testing'

const account = { parentId: null, group: false, categoryId: 1, type: 'general', currency: null, active: true, control: false, keptFor: '' }
const accounts: Account[] = [
  { ...account, id: 1, code: '1010', name: 'Main bank', type: 'bank' },
  { ...account, id: 2, code: '1020', name: 'Dollar bank', type: 'bank', currency: 'USD' },
  { ...account, id: 3, code: '1100', name: 'Customers', type: 'receivable', control: true },
  { ...account, id: 5, code: '6000', name: 'Costs', group: true },
  { ...account, id: 6, code: '6100', name: 'Rent', parentId: 5 },
  { ...account, id: 7, code: '6200', name: 'Old rent', parentId: 5, active: false },
]
const noRules: PostingRules = { balancing: null, journalLimit: null, todayIn: null, posted: false, rules: [], documents: [{ code: 'journal', name: 'Journal', party: '', side: '', role: '', credit: false }] }
const rule = (id: number, accountId: number | null, name: string, valueId: number | null = null): DimensionRule => ({ id, accountId, dimensionId: 3, document: null, rule: name, valueId })
const status = (name: string) => [{ id: 1, starts: '2026-01-01', ends: '2026-01-31', periods: [{ id: 1, number: 1, starts: '2026-01-01', ends: '2026-01-31', status: name }] }]

const entry: Entry = { line: 1, accountId: 6, account: '6100 Rent', sub: null, note: 'Shop', debit: '1250.5', credit: '0', currency: 'KES', currencyAmount: '1250.5', automatic: false, tax: null, taxOf: null, values: [{ id: 32, dimension: 'Branch', column: 1, code: 'MSA', name: 'Mombasa' }] }
const journal: Journal = {
  id: 9, number: 'JV-00001', date: '2026-01-31', adjustment: false, reference: 'R1', description: 'Rent', total: '1250.5', complete: true,
  postedAt: '2026-01-31T09:00:00Z', postedBy: 'Asha', reverses: null, reversedBy: null,
  entries: [
    entry,
    { ...entry, line: 2, accountId: 2, account: '1020 Dollar bank', note: '', debit: '0', credit: '1250.5', currency: 'USD', currencyAmount: '-10', values: [] },
    { ...entry, line: 3, accountId: 1, account: '1900 Clearing', debit: '0', credit: '0.5', automatic: true },
  ],
}

beforeEach(() => {
  answers['GET companies/5/accounts'] = { body: accounts }
  answers['GET dimensions'] = { body: [{ id: 3, code: 'BRANCH', name: 'Branch', column: 1, companyIds: [5], values: branches }] }
  answers['GET dimension-combinations'] = { body: [] }
  answers['GET companies/5/years'] = { body: status('open') }
  answers['GET companies/5/posting-rules'] = { body: noRules }
  answers['GET companies/5/journals'] = { body: [] }
  answers['GET companies/5/journal-drafts'] = { body: [] }
  answers['GET companies/5/journal-batches'] = { body: [] }
  answers['GET companies/5/journal-approval'] = { body: { on: false } }
  answers['GET companies/5/journal-templates'] = { body: [] }
  answers['GET companies/5/journals/9'] = { body: journal }
})

const field = (page: Page, label: string) => page.get(`[aria-label="${label}"]`)
const fill = async (page: Page, values: Record<string, string | number>) => {
  for (const [label, value] of Object.entries(values)) await field(page, label).setValue(value)
}
/** Changes a text field and leaves it, as setValue does not send the change event for one. */
const type = async (page: Page, values: Record<string, string>) => {
  for (const [label, value] of Object.entries(values)) {
    await field(page, label).setValue(value)
    await field(page, label).trigger('change')
  }
}
const findings = (page: Page) => page.findAll('[aria-labelledby=before] li').map((li) => li.text())
const postButton = (page: Page) => page.findAll('button').find((b) => b.text() === 'Post journal')!
const lastSent = () => sent.findLast((s) => !s.address.startsWith('GET'))
const submit = async (page: Page) => {
  await page.get('main form').trigger('submit')
  await flushPromises()
}

async function rentJournal() {
  const page = await open('/journals/new')
  await page.get('[name=date]').setValue('2026-01-31')
  await page.get('[name=description]').setValue('Rent')
  await type(page, { 'Account of line 1': 'rent', 'Debit of line 1': '1000', 'Account of line 2': '1010', 'Credit of line 2': '900' })
  return page
}

test('reads and writes amounts exactly', () => {
  for (const [text, units] of [['1250.5', 12505000n], ['1,250.50', 12505000n], [' 12,345,678.1234 ', 123456781234n], ['0.0001', 1n]] as const) {
    expect(toUnits(text)).toBe(units)
  }
  for (const text of ['', '1,50', '12,34.5', '1.23456', '-5', '1e3', '.5', 'x', '1 000']) expect(toUnits(text)).toBeUndefined()
  expect([money(12505000n), money(123456781234n), money(-1n), money(0n), money(10000000n)]).toEqual(['1,250.50', '12,345,678.1234', '-0.0001', '0.00', '1,000.00'])
  expect([shown('-1250.5'), shown('9007199254740993.25'), plain(' 1,000.50 '), plain('1,50')]).toEqual(['-1,250.50', '9,007,199,254,740,993.25', '1000.50', '1,50'])
  expect(dayName('2026-01-31')).toBe('31 Jan 2026')
})

test('finds the nearest rule', () => {
  const rules = [rule(1, null, 'required'), rule(2, 5, 'blocked')]
  expect(ruleFor(rules, accounts, 6, 3)?.id).toBe(2)
  expect(ruleFor([...rules, rule(3, 6, 'optional')], accounts, 6, 3)?.id).toBe(3)
  expect(ruleFor(rules, accounts, 1, 3)?.id).toBe(1)
  expect(ruleFor(rules, accounts, 1, 4)).toBeUndefined()
  // At the same place, one for journals comes first, and one for another document does not count.
  const others = [{ ...rule(4, 5, 'optional'), document: 'sales_invoice' }, { ...rule(5, 6, 'required'), document: 'sales_invoice' }]
  expect(ruleFor([...others, ...rules], accounts, 6, 3)?.id).toBe(2)
  expect(ruleFor([...rules, { ...rule(6, 5, 'optional'), document: 'journal' }], accounts, 6, 3)?.id).toBe(6)
})

test('posts a journal once it balances', async () => {
  answers['POST companies/5/journals'] = { body: { id: 9, number: 'JV-00001' } }
  const page = await rentJournal()
  expect(findings(page)).toEqual(['Debits and credits differ by 100.00', 'January 2026 is open'])
  expect(postButton(page).attributes('disabled')).toBeDefined()
  await type(page, { 'Credit of line 2': '1000' })
  await fill(page, { 'Branch of line 1': 32 })
  await press(page, 'Add line') // stays empty, and is left out
  expect(findings(page)).toEqual(['Debits equal credits', 'January 2026 is open'])
  expect(postButton(page).attributes('disabled')).toBeUndefined()
  await submit(page)
  const line = { type: '', note: '', debit: '', credit: '', currencyAmount: '', valueIds: [], tax: null }
  expect(lastSent()).toEqual({
    address: 'POST companies/5/journals',
    body: {
      key: expect.stringMatching(/^[0-9a-f]{32}$/), draft: null, date: '2026-01-31', reference: '', description: 'Rent',
      lines: [{ ...line, accountId: 6, debit: '1000.00', valueIds: [32] }, { ...line, accountId: 1, credit: '1000.00' }],
    },
  })
  expect(router.currentRoute.value.fullPath).toBe('/journals/9?company=5')
  expect(page.get('h1').text()).toContain('JV-00001')
})

test('a second try sends the same key', async () => {
  answers['POST companies/5/journals'] = { status: 422, body: { error: 'Line 1: no.' } }
  const page = await rentJournal()
  await type(page, { 'Credit of line 2': '1000' })
  await submit(page)
  expect(page.get('[role=alert] p').text()).toBe('Line 1: no.')
  await submit(page)
  const keys = sent.filter((s) => s.address.startsWith('POST')).map((s) => (s.body as { key: string }).key)
  expect(keys).toHaveLength(2)
  expect(keys[0]).toBe(keys[1])
})

test('offers only accounts that a journal can use', async () => {
  const page = await open('/journals/new')
  expect(page.findAll('datalist option').map((o) => o.attributes('value'))).toEqual(['1010 Main bank', '1020 Dollar bank', '6100 Rent'])
  await type(page, { 'Account of line 1': 'bank' }) // two fit
  expect(page.text()).toContain('Choose an account from the list')
})

test('a wrong amount is pointed out and never guessed', async () => {
  const page = await rentJournal()
  await type(page, { 'Debit of line 1': '1,50' })
  expect(page.text()).toContain('Type it like 1,250.50')
  expect(findings(page)).toContain('Line 1 is not finished')
  await type(page, { 'Credit of line 1': '5' }) // a line has one side
  expect((field(page, 'Debit of line 1').element as HTMLInputElement).value).toBe('')
})

test('asks for the amount in the currency of the account', async () => {
  const page = await rentJournal()
  await type(page, { 'Account of line 2': '1020', 'Credit of line 2': '1000' })
  expect(findings(page)).toContain('Line 2 is not finished')
  await type(page, { 'USD amount of line 2': '7.75' })
  expect(findings(page)).toEqual(['Debits equal credits', 'January 2026 is open'])
})

test('shows what the rules do before posting', async () => {
  answers['GET companies/5/posting-rules'] = { body: { ...noRules, balancing: { dimensionId: 3, clearingAccountId: 1 }, rules: [rule(1, 5, 'default', 32)] } }
  const page = await rentJournal()
  await type(page, { 'Credit of line 2': '1000' })
  expect((field(page, 'Branch of line 1').element as HTMLSelectElement).value).toBe('32')
  expect(findings(page)).toContain('Every line needs a value for Branch')
  await fill(page, { 'Branch of line 2': 33 })
  expect(findings(page)).toContain('Every Branch must balance, so 2 clearing lines are added when you post')
  await fill(page, { 'Branch of line 2': 32 })
  expect(findings(page)).toContain('Every Branch balances by itself')
})

test.each([
  ['closed', undefined, 'January 2026 is closed', false],
  ['future', undefined, 'January 2026 is not open yet', false],
  ['adjusting', undefined, 'January 2026 takes only adjustments, so this is posted as one', true],
  ['adjusting', ['journals.view', 'journals.post'], 'January 2026 takes only adjustments, and you may not post them', false],
])('a period that is %s, for %j', async (name, permissions, text, possible) => {
  answers['GET companies/5/years'] = { body: status(name) }
  if (permissions) answers['GET me'] = { body: { ...me, permissions: [], companies: [{ ...me.companies[0], permissions }] } }
  const page = await rentJournal()
  await type(page, { 'Credit of line 2': '1000' })
  expect(findings(page)).toContain(text)
  expect(postButton(page).attributes('disabled') === undefined).toBe(possible)
})

test('saves a draft, saves it again and posts it', async () => {
  answers['POST companies/5/journal-drafts'] = { body: { id: 4, version: 1 } }
  answers['PUT companies/5/journal-drafts/4'] = {}
  answers['POST companies/5/journals'] = { body: { id: 9, number: 'JV-00001' } }
  const page = await rentJournal()
  await press(page, 'Save draft')
  expect(router.currentRoute.value.query.draft).toBe('4')
  await type(page, { 'Credit of line 2': '1000' })
  await press(page, 'Save draft')
  expect(lastSent()).toMatchObject({ address: 'PUT companies/5/journal-drafts/4', body: { version: 1 } })
  await submit(page)
  expect(lastSent()).toMatchObject({ address: 'POST companies/5/journals', body: { draft: { id: 4, version: 2 } } })
})

test('lists drafts and journals, and removes a draft after a second press', async () => {
  const draft = { id: 4, version: 2, date: '', reference: '', description: 'Later', batchId: null, lines: [{ accountId: 6, note: '', debit: '12', credit: '', currencyAmount: '', valueIds: [] }], savedAt: '2026-01-31T09:00:00Z', savedBy: 'Omar' }
  answers['GET companies/5/journal-drafts'] = { body: [draft] }
  answers['GET companies/5/journals'] = { body: [{ ...journal, complete: false, entries: [] }] }
  answers['DELETE companies/5/journal-drafts/4'] = {}
  const page = await open('/journals')
  expect(page.text()).toContain('Omar')
  expect(page.text()).toContain('1,250.50 Your lines only')
  await press(page, 'Remove draft Later')
  expect(lastSent()).toBeUndefined()
  await press(page, 'Remove')
  expect(lastSent()?.address).toBe('DELETE companies/5/journal-drafts/4')
  await page.get('a[href*="draft=4"]').trigger('click')
  await flushPromises()
  expect((field(page, 'Debit of line 1').element as HTMLInputElement).value).toBe('12.00')
})

test('reverses with a reason and opens the reversal', async () => {
  answers['POST companies/5/journals/9/reverse'] = { body: { id: 10, number: 'JV-00002' } }
  answers['GET companies/5/journals/10'] = { body: { ...journal, id: 10, number: 'JV-00002', reverses: { id: 9, number: 'JV-00001' } } }
  const page = await open('/journals/9?company=5')
  expect(page.text()).toContain('Added automatically')
  expect(page.text()).toContain('USD 10.00')
  await press(page, 'Reverse')
  await page.get('[name=reason]').setValue('Paid twice')
  await submit(page)
  expect(lastSent()).toMatchObject({ address: 'POST companies/5/journals/9/reverse', body: { reason: 'Paid twice', key: expect.any(String) } })
  expect(page.get('h1').text()).toContain('JV-00002')
  expect(page.text()).toContain('This reverses JV-00001')
  expect(page.findAll('button').some((b) => b.text() === 'Reverse')).toBe(false)
})

test('copies a journal without the lines that the system added', async () => {
  const page = await open('/journals/9?company=5')
  await page.get('a[href*="copy=9"]').trigger('click')
  await flushPromises()
  expect(page.findAll('tbody tr')).toHaveLength(2)
  const values = ['Account of line 1', 'Debit of line 1', 'Branch of line 1', 'Credit of line 2', 'USD amount of line 2'].map((l) => (field(page, l).element as HTMLInputElement).value)
  expect(values).toEqual(['6100 Rent', '1,250.50', '32', '1,250.50', '10.00'])
})

test('someone who only sees journals gets no buttons to change them', async () => {
  answers['GET me'] = { body: { ...me, permissions: [], companies: [{ ...me.companies[0], permissions: ['journals.view'] }] } }
  const page = await open('/journals/9?company=5')
  expect(page.text()).toContain('JV-00001')
  expect(page.findAll('main button, main a').map((b) => b.text())).toEqual(['All journals', 'Print'])
  expect(sent.some((s) => s.address.includes('drafts'))).toBe(false)
})

const activity = { id: 4, code: 'ACTIVITY', name: 'Activity', column: 2, companyIds: [5], values: [{ id: 41, dimensionId: 4, code: 'FISH', name: 'Fishing', parentId: null, group: false, active: true }] }
const project = { id: 6, code: 'PROJECT', name: 'Project', column: null, companyIds: [5], values: [{ id: 61, dimensionId: 6, code: 'P1', name: 'Pier', parentId: null, group: false, active: true }] }
const branch = { id: 3, code: 'BRANCH', name: 'Branch', column: 1, companyIds: [5], values: branches }

const heads = (page: Page) => page.findAll('thead th').map((h) => h.text()).slice(4, -3)

test('shows other dimensions when asked', async () => {
  answers['GET dimensions'] = { body: [branch, activity, project] }
  const page = await open('/journals/new')
  expect(heads(page)).toEqual(['Branch', 'Activity'])
  await press(page, 'More dimensions')
  expect(heads(page)).toEqual(['Branch', 'Activity', 'Project'])
  expect(page.findAll('button').some((b) => b.text() === 'More dimensions')).toBe(false)
})

test('an account that takes one value only gets that value, and its column', async () => {
  answers['GET dimensions'] = { body: [branch, activity, project] }
  answers['GET companies/5/posting-rules'] = { body: { ...noRules, rules: [{ ...rule(1, 6, 'within', 61), dimensionId: 6 }] } }
  const page = await open('/journals/new')
  expect(heads(page)).toEqual(['Branch', 'Activity'])
  await type(page, { 'Account of line 1': 'rent' })
  expect(heads(page)).toEqual(['Branch', 'Activity', 'Project'])
  expect((field(page, 'Project of line 1').element as HTMLSelectElement).value).toBe('61')
})

test('a posted journal keeps the order of the dimensions', async () => {
  const value = { id: 1, code: 'X', name: 'X' }
  const values = [{ ...value, dimension: 'Class', column: null }, { ...value, dimension: 'Activity', column: 2 }]
  answers['GET companies/5/journals/9'] = { body: { ...journal, entries: [{ ...entry, values }, { ...entry, line: 2 }] } }
  const page = await open('/journals/9?company=5')
  expect(page.findAll('thead th').map((h) => h.text()).filter((h) => ['Branch', 'Activity', 'Class'].includes(h))).toEqual(['Branch', 'Activity', 'Class'])
})

test('names the line with values that cannot be used together', async () => {
  answers['GET dimensions'] = { body: [branch, activity, project] }
  answers['GET dimension-combinations'] = { body: [
    { id: 1, firstDimensionId: 3, firstValueId: 31, secondDimensionId: 4, secondValueId: 41 }, // all of Coast
    { id: 2, firstDimensionId: 4, firstValueId: null, secondDimensionId: 6, secondValueId: null },
  ] }
  const page = await rentJournal()
  await type(page, { 'Credit of line 2': '1000' })
  await fill(page, { 'Branch of line 1': 33, 'Activity of line 1': 41 })
  expect(postButton(page).attributes('disabled')).toBeUndefined()
  await fill(page, { 'Branch of line 1': 32 })
  expect(findings(page)).toContain('Line 1: Mombasa and Fishing cannot be used together')
  expect(postButton(page).attributes('disabled')).toBeDefined()
  await press(page, 'More dimensions')
  await fill(page, { 'Branch of line 1': 33, 'Project of line 1': 61 })
  expect(findings(page)).toContain('Line 1: Fishing and Pier cannot be used together')
})

test('changes the settings and rules of a company', async () => {
  answers['PUT companies/5/posting-rules'] = {}
  answers['POST companies/5/dimension-rules'] = {}
  answers['DELETE companies/5/dimension-rules/1'] = {}
  answers['GET companies/5/posting-rules'] = { body: { ...noRules, rules: [rule(1, 6, 'within', 31)] } }
  const page = await open('/finance-setup')
  expect(page.get('tbody').text()).toContain('Within Coast')
  await page.get('[name=balancing]').setValue(3)
  await page.get('[name=clearing]').setValue(1)
  await page.get('[name=limit]').setValue('500,000')
  await submit(page)
  expect(lastSent()?.body).toEqual({ balancing: { dimensionId: 3, clearingAccountId: 1 }, journalLimit: '500000', todayIn: null, reason: '' })
  expect(page.text()).toContain('Settings saved')
  await press(page, 'Add rule')
  await page.get('[name=rule]').setValue('default')
  await page.get('[name=value]').setValue(33)
  await page.findAll('main form')[1]!.trigger('submit')
  await flushPromises()
  expect(lastSent()?.body).toEqual(rule(0, null, 'default', 33))
  await press(page, 'Remove rule for Branch on 6100 Rent')
  await press(page, 'Remove')
  expect(lastSent()?.address).toBe('DELETE companies/5/dimension-rules/1')
})

const line = { accountId: 6, note: '', debit: '12', credit: '', currencyAmount: '', valueIds: [] }
const saved = { version: 1, date: '2026-01-31', reference: '', batchId: 8, lines: [line], savedAt: '2026-01-31T09:00:00Z', savedBy: 'Omar' }
const template = { id: 3, name: 'Monthly rent', date: '', reference: 'RENT', description: 'Rent', lines: [line, { ...line, accountId: 1, debit: '', credit: '12' }] }

test('posts a batch, shows what went wrong and keeps going', async () => {
  answers['GET companies/5/journal-batches'] = { body: [{ id: 8, name: 'December' }] }
  answers['GET companies/5/journal-drafts'] = { body: [{ ...saved, id: 13, description: 'Third' }, { ...saved, id: 12, description: 'Second' }, { ...saved, id: 11, description: 'First' }] }
  answers['POST companies/5/journal-drafts/11/post'] = { body: { id: 1, number: 'JV-00001' } }
  answers['POST companies/5/journal-drafts/12/post'] = { status: 422, body: { error: 'The period is closed.' } }
  answers['POST companies/5/journal-drafts/13/post'] = { body: { id: 2, number: 'JV-00002' } }
  const page = await open('/journals')
  await press(page, 'Check')
  expect(lastSent()?.body).toEqual({ version: 1, check: true })
  await press(page, 'Close')
  await press(page, 'Post all')
  expect(page.text()).toContain('Post 3 drafts?')
  await press(page, 'Post')
  const posts = sent.filter((s) => s.address.endsWith('/post')).slice(3)
  expect(posts.map((s) => s.address.split('/')[3])).toEqual(['11', '12', '13'])
  const window = page.get('[role=dialog]')
  expect(window.text()).toContain('3 of 3100%')
  expect(window.findAll('li').map((l) => l.text())).toEqual(['Second, 12.00The period is closed.'])
  expect(page.text()).toContain('2 journals posted')
  await press(page, 'Close')
  expect(page.find('[role=dialog]').exists()).toBe(false)
})

test('adds a batch and saves a draft in it', async () => {
  answers['POST companies/5/journal-batches'] = {}
  answers['POST companies/5/journal-drafts'] = { body: { id: 4, version: 1 } }
  const page = await open('/journals')
  await press(page, 'New batch')
  await page.get('[name=batch]').setValue('December')
  answers['GET companies/5/journal-batches'] = { body: [{ id: 8, name: 'December' }] }
  await submit(page)
  expect(lastSent()).toEqual({ address: 'POST companies/5/journal-batches', body: { name: 'December' } })
  await page.get('a[href*="batch=8"]').trigger('click')
  await flushPromises()
  await press(page, 'Save draft')
  expect(lastSent()?.body).toMatchObject({ batchId: 8 })
})

test('starts from a template and saves one', async () => {
  answers['GET companies/5/journal-templates'] = { body: [template] }
  answers['PUT companies/5/journal-templates/3'] = {}
  const page = await open('/journals/new')
  await page.get('[name=date]').setValue('2026-01-15')
  await page.get('[name=template]').setValue(3)
  expect((page.get('[name=date]').element as HTMLInputElement).value).toBe('2026-01-15')
  expect(findings(page)).toEqual(['Debits equal credits', 'January 2026 is open'])
  await press(page, 'Save as template')
  await page.get('[name=template-name]').setValue('Rent')
  await press(page, 'Save template')
  expect(lastSent()).toMatchObject({ address: 'PUT companies/5/journal-templates/3', body: { name: 'Rent', description: 'Rent' } })
  expect(page.text()).toContain('Template Rent saved')
})

test('asks for a reason to change how a company with postings balances', async () => {
  answers['PUT companies/5/posting-rules'] = {}
  answers['GET companies/5/posting-rules'] = { body: { ...noRules, posted: true, balancing: { dimensionId: 3, clearingAccountId: 1 } } }
  const page = await open('/finance-setup')
  expect(page.find('[name=reason]').exists()).toBe(false)
  await page.get('[name=clearing]').setValue(6)
  await page.get('[name=reason]').setValue('New clearing account')
  await submit(page)
  expect(lastSent()?.body).toMatchObject({ reason: 'New clearing account', balancing: { clearingAccountId: 6 } })
})

const choose = async (page: Page, file: Uint8Array) => {
  const input = page.get('[name=workbook]')
  Object.defineProperty(input.element, 'files', { value: [{ arrayBuffer: async () => file.slice().buffer }], configurable: true })
  await input.trigger('change')
  await vi.waitFor(() => expect(page.find('[aria-labelledby=load] [role=alert]').exists() || !page.find('[name=workbook]').exists()).toBe(true))
}
const sheet = (rows: (string | number)[][]) => {
  const cell = (v: string | number) => (typeof v === 'number' ? `<c><v>${v}</v></c>` : `<c t="inlineStr"><is><t>${v}</t></is></c>`)
  return zipSync({
    'xl/workbook.xml': strToU8('<workbook xmlns="m" xmlns:r="r"><sheets><sheet r:id="a"/></sheets></workbook>'),
    'xl/_rels/workbook.xml.rels': strToU8('<Relationships xmlns="x"><Relationship Id="a" Target="/xl/worksheets/s.xml"/></Relationships>'),
    'xl/worksheets/s.xml': strToU8(`<worksheet xmlns="m">${rows.map((r) => `<row>${r.map(cell).join('')}</row>`).join('')}</worksheet>`),
  })
}

test('loads lines from Excel into the page, and saves nothing', async () => {
  const page = await rentJournal()
  await press(page, 'Load from Excel')
  expect(page.get('[aria-labelledby=load]').text()).toContain('Account, Note, Debit, Credit, Branch')
  await choose(page, sheet([['Account', 'Debit', 'Credit'], [6100, 'x', '']]))
  expect(page.get('[aria-labelledby=load] [role=alert]').text()).toContain('Row 2: x is not an amount')
  expect((field(page, 'Debit of line 1').element as HTMLInputElement).value).toBe('1,000.00') // as typed before
  await choose(page, sheet([['Account', 'Debit', 'Credit', 'Branch'], [6100, 12.5, '', 'MSA'], [1010, '', 12.5, '']]))
  expect((field(page, 'Debit of line 1').element as HTMLInputElement).value).toBe('12.50')
  expect(findings(page)).toEqual(['Debits equal credits', 'January 2026 is open'])
  expect(page.text()).toContain('2 lines loaded')
  expect(lastSent()).toBeUndefined()
})

test('warns about a reference that was used before', async () => {
  answers['GET companies/5/journal-reference?text=R%201'] = { body: { id: 9, number: 'JV-00001', date: '2026-01-31' } }
  const page = await rentJournal()
  await type(page, { 'Credit of line 2': '1000' })
  await page.get('[name=reference]').setValue('R 1')
  await page.get('[name=reference]').trigger('change')
  await flushPromises()
  expect(findings(page)).toContain('JV-00001 of 31 Jan 2026 has the same reference. You can still post this one')
  expect(postButton(page).attributes('disabled')).toBeUndefined()
  await page.get('[name=reference]').setValue('R 2')
  expect(findings(page)).toHaveLength(2)
})

test('points out a date after today when the company refuses those', async () => {
  answers['GET companies/5/posting-rules'] = { body: { ...noRules, todayIn: 'Africa/Nairobi' } }
  const page = await rentJournal()
  await page.get('[name=date]').setValue('2199-01-31')
  expect(findings(page)).toContain('This date is after today, and your company does not allow that')
})

test('prints a voucher', async () => {
  const print = vi.fn()
  vi.stubGlobal('print', print)
  const page = await open('/journals/9')
  await press(page, 'Print')
  expect(print).toHaveBeenCalled()
  expect(page.text()).toContain('Approved by')
})

test('refuses dates after today in the chosen time zone', async () => {
  answers['PUT companies/5/posting-rules'] = {}
  const page = await open('/finance-setup')
  expect(page.find('[name=time-zone]').exists()).toBe(false)
  await page.get('[name=refuse-later]').setValue(true)
  await page.get('[name=time-zone]').setValue('Africa/Nairobi')
  await submit(page)
  expect(lastSent()?.body).toMatchObject({ todayIn: 'Africa/Nairobi' })
})

test('a line can name a customer or a bank account', async () => {
  const kept = accounts.map((a) => ({ ...a, keptFor: { 2: 'bank', 3: 'customer' }[a.id] ?? '' }))
  Object.assign(answers, {
    'GET companies/5/accounts': { body: kept },
    'GET companies/5/sub-accounts': { body: subs },
    'GET companies/5/posting-rules': { body: { ...noRules, rules: [rule(1, 3, 'default', 33)] } },
    'POST companies/5/journals': { body: { id: 9, number: 'JV-00001' } },
  })
  const page = await rentJournal()
  expect(page.findAll('#accounts- option').map((o) => o.attributes('value'))).toEqual(['1010 Main bank', '6100 Rent'])
  expect(page.findAll('#accounts-customer option').map((o) => o.attributes('value'))).toEqual(['C1 Amina Stores'])
  await field(page, 'Type of line 1').setValue('customer')
  expect((field(page, 'Account of line 1').element as HTMLInputElement).value).toBe('')
  expect(findings(page)).toContain('Line 1 is not finished')
  await type(page, { 'Account of line 1': 'amina' })
  expect((field(page, 'Branch of line 1').element as HTMLSelectElement).value).toBe('33') // by the rule of its ledger account
  await field(page, 'Type of line 2').setValue('bank')
  await type(page, { 'Account of line 2': 'usd1', 'Credit of line 2': '1000' })
  expect(findings(page)).toContain('Line 2 is not finished')
  await type(page, { 'USD amount of line 2': '8' }) // the account is kept in dollars
  await submit(page)
  expect(lastSent()?.body).toMatchObject({ lines: [{ type: 'customer', accountId: 6, debit: '1000.00', valueIds: [33] }, { type: 'bank', accountId: 8, credit: '1000.00', currencyAmount: '8.00' }] })
})

test('a posted line shows its customer', async () => {
  const sub = { type: 'customer', typeName: 'Customer', id: 6, code: 'C1', name: 'Amina Stores' }
  answers['GET companies/5/journals/9'] = { body: { ...journal, entries: [{ ...entry, accountId: 3, account: '1100 Customers', sub }] } }
  expect((await open('/journals/9')).get('tbody').text()).toContain('Customer C1 Amina Stores1100 Customers')
})

test('a copy keeps the customer', async () => {
  const sub = { type: 'customer', typeName: 'Customer', id: 6, code: 'C1', name: 'Amina Stores' }
  answers['GET companies/5/journals/9'] = { body: { ...journal, entries: [{ ...entry, accountId: 3, account: '1100 Customers', sub }] } }
  answers['GET companies/5/sub-accounts'] = { body: subs }
  const copy = await open('/journals/new?copy=9')
  expect((field(copy, 'Type of line 1').element as HTMLSelectElement).value).toBe('customer')
  expect((field(copy, 'Account of line 1').element as HTMLInputElement).value).toBe('C1 Amina Stores')
})

const vat: TaxCode = {
  id: 4, code: 'VAT', name: 'VAT', kind: 'taxed', outputAccountId: null, inputAccountId: 1, active: true,
  rates: [{ from: '2026-01-01', rate: '16', recoverable: '100' }, { from: '2026-02-01', rate: '14', recoverable: '100' }],
}
const taxed = (codes: TaxCode[]) => { answers['GET companies/5/tax'] = { body: { rounding: 'line', codes, rules: [] } } }

test('a line can have a tax code', async () => {
  taxed([vat, { ...vat, id: 5, code: 'OLD', active: false }])
  answers['POST companies/5/journals'] = { body: { id: 9, number: 'JV-00001' } }
  const page = await rentJournal()
  await type(page, { 'Credit of line 2': '1000' })
  const select = field(page, 'Tax of line 1')
  expect(select.findAll('option').map((o) => o.text())).toEqual(['No tax', 'VAT, 16%'])
  await select.setValue('purchases 4')
  expect(findings(page)).toContain('Amounts with a tax code include the tax. It gets lines of its own when you post')
  await page.get('[name=date]').setValue('2025-12-31')
  expect(findings(page)).toContain('Line 1: the tax code VAT has no rate on this date')
  await page.get('[name=date]').setValue('2026-01-31')
  await submit(page)
  expect(lastSent()?.body).toMatchObject({ lines: [{ accountId: 6, debit: '1000.00', tax: { codeId: 4, side: 'purchases' } }, { tax: null }] })
})

test('another type of line takes the tax away', async () => {
  taxed([vat])
  const page = await rentJournal()
  await field(page, 'Tax of line 1').setValue('purchases 4')
  await field(page, 'Type of line 1').setValue('customer')
  expect(page.find('[aria-label="Tax of line 1"]').exists()).toBe(false)
  await field(page, 'Type of line 1').setValue('')
  expect((field(page, 'Tax of line 1').element as HTMLSelectElement).value).toBe('')
})

test('shows posted tax, and a copy starts from the typed amounts', async () => {
  taxed([{ ...vat, active: false }])
  const tax = { codeId: 4, side: 'purchases', code: 'VAT', kind: 'taxed', rate: '16', typed: '1160' }
  answers['GET companies/5/journals/9'] = { body: { ...journal, entries: [
    { ...entry, debit: '1000', tax }, { ...entry, line: 2, accountId: 1, debit: '0', credit: '1160' }, { ...entry, line: 3, debit: '160', taxOf: 1 },
  ] } }
  const page = await open('/journals/9?company=5')
  expect(page.get('tbody').text()).toContain('VAT, 16%, 1,160.00 with tax')
  expect(page.get('tbody').text()).toContain('Tax of line 1')
  page.unmount()
  const copy = await open('/journals/new?copy=9')
  expect(copy.findAll('tbody tr')).toHaveLength(2)
  expect((field(copy, 'Debit of line 1').element as HTMLInputElement).value).toBe('1,160.00')
  // The code is kept and pointed out, because without it the whole amount would become cost.
  expect((field(copy, 'Tax of line 1').element as HTMLSelectElement).value).toBe('purchases 4')
  expect(findings(copy)).toContain('Line 1: the tax code VAT is switched off')
})

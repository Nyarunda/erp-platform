import { strToU8, zipSync } from 'fflate'
import { expect, test } from 'vitest'
import type { Account, Dimension, DimensionRule } from './api'
import { linesFrom } from './journalLines'
import { branches, subs } from './testing'
import { readWorkbook } from './workbook'

const account = { parentId: null, group: false, categoryId: 1, type: 'general', currency: null, active: true, control: false, keptFor: '' }
const accounts: Account[] = [
  { ...account, id: 1, code: '1010', name: 'Main bank', type: 'bank' },
  { ...account, id: 3, code: '1100', name: 'Customers', control: true },
  { ...account, id: 5, code: '6000', name: 'Costs', group: true },
  { ...account, id: 6, code: '6100', name: 'Rent' },
  { ...account, id: 7, code: '6200', name: 'Old rent', active: false },
]
const dimensions = [{ id: 3, code: 'BRANCH', name: 'Branch', companyIds: [5], values: branches }] as unknown as Dimension[]
const read = (rows: string[][], rules: DimensionRule[] = []) =>
  linesFrom(rows.map((cells, i) => ({ number: i + 1, cells })), accounts, dimensions, rules, subs)

/** A workbook in the form that Excel writes, with the sheet under a name of its own. */
function workbook(rows: string, shared = '', parts: Record<string, string> = {}) {
  const main = 'xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"'
  const files: Record<string, string> = {
    'xl/workbook.xml': `<workbook ${main} xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="January" sheetId="7" r:id="rId3"/><sheet name="Notes" sheetId="8" r:id="rId4"/></sheets></workbook>`,
    'xl/_rels/workbook.xml.rels': '<Relationships xmlns="x"><Relationship Id="rId4" Target="worksheets/sheet1.xml"/><Relationship Id="rId3" Target="worksheets/sheet2.xml"/></Relationships>',
    'xl/worksheets/sheet1.xml': `<worksheet ${main}/>`,
    'xl/worksheets/sheet2.xml': `<worksheet ${main}><sheetData>${rows}</sheetData></worksheet>`,
    'xl/sharedStrings.xml': `<sst ${main}>${shared}</sst>`,
    ...parts,
  }
  return zipSync(Object.fromEntries(Object.entries(files).map(([name, text]) => [name, strToU8(text)])))
}

test('reads the first sheet as Excel shows it', () => {
  const rows = readWorkbook(workbook(
    '<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row>' // B1 is empty
    + '<row r="4"><c r="A4"><v>6100</v></c><c r="B4"><v>0.30000000000000004</v></c><c r="C4"><f>1+1</f><v>1250.5</v></c><c r="AB4" t="inlineStr"><is><t> x </t></is></c></row>'
    + '<row><c><v>1.5E3</v></c><c t="str"><v>a</v></c><c t="e"><v>#REF!</v></c></row>',
    '<si><t>Account</t></si><si><r><t>De</t></r><r><t>bit</t></r><rPh sb="0" eb="1"><t>no</t></rPh></si>',
  ))
  expect(rows.map((r) => r.number)).toEqual([1, 4, 5])
  expect(rows[0]!.cells).toEqual(['Account', '', 'Debit'])
  expect(rows[1]!.cells.slice(0, 3)).toEqual(['6100', '0.3', '1250.5'])
  expect(rows[1]!.cells[27]).toBe('x')
  expect(rows[2]!.cells).toEqual(['1500', 'a', '#REF!'])
})

test('refuses files that are no workbook or are too large', () => {
  for (const file of [new Uint8Array(), strToU8('Account,Debit'), zipSync({ 'a.txt': strToU8('a') }), new Uint8Array(5_000_001)]) {
    expect(() => readWorkbook(file)).toThrow()
  }
  expect(() => readWorkbook(workbook('', '', { 'xl/sharedStrings.xml': ' '.repeat(50_000_001) }))).toThrow('too large')
})

test('turns rows into lines', () => {
  const got = read([
    ['ACCOUNT', 'note', 'Debit', 'Credit', 'Branch', 'Cost code'],
    ['6100', 'Shop\n1', '1,250.50', '0', 'msa', 'x'],
    ['', '', '', '', '', ''],
    ['1010 Main bank', '', '', '1250.5', 'Nairobi', ''],
  ])
  expect(got.problems).toEqual([])
  expect(got.unused).toEqual(['Cost code'])
  const line = { type: '', note: '', debit: '', credit: '', currencyAmount: '', tax: null }
  expect(got.lines).toEqual([
    { ...line, accountId: 6, note: 'Shop 1', debit: '1,250.50', valueIds: [32] },
    { ...line, accountId: 1, credit: '1250.5', valueIds: [33] },
  ])
})

test('names every problem with its row', () => {
  const head = ['Account', 'Debit', 'Credit', 'Branch']
  const { problems } = read([
    head, ['9999', '1', '', ''], ['1100', '1', '', ''], ['6000', '1', '', ''], ['6200', '1', '', ''], ['', '1', '', ''],
    ['6100', '-5', '', ''], ['6100', '1', '1', ''], ['6100', '', '', ''], ['6100', '1', '', 'Coast'], ['6100', '1.00001', '', ''], ['6100', '1', '', 'NBO'],
  ], [{ id: 1, accountId: 6, dimensionId: 3, document: null, rule: 'blocked', valueId: null }])
  expect(problems).toEqual([
    'Row 2: there is no account 9999.',
    'Row 3: 1100 Customers is a control account, so a journal cannot use it.',
    'Row 4: 6000 Costs is a group, so a journal cannot use it.',
    'Row 5: 6200 Old rent is switched off, so a journal cannot use it.',
    'Row 6: there is no account.',
    'Row 7: -5 is not an amount such as 1250.50.',
    'Row 8: enter either a debit or a credit.',
    'Row 9: enter either a debit or a credit.',
    'Row 10: Coast is not a Branch that a line can have.',
    'Row 11: 1.00001 is not an amount such as 1250.50.',
    'Row 12: this account takes no Branch.',
  ])
  expect(read([]).problems[0]).toContain('needs the headings')
  expect(read([['Account', 'Amount']]).problems[0]).toContain('needs the headings')
  expect(read([[...head, 'debit'], ['6100', '1']]).problems[0]).toContain('same heading')
  expect(read([head]).problems[0]).toContain('no lines')
  expect(read([head, ...Array.from({ length: 501 }, () => ['6100', '1'])]).problems[0]).toContain('up to 500')
})

test('finds each account in its own type', () => {
  const kept = accounts.map((a) => (a.id === 3 ? { ...a, keptFor: 'customer' } : a))
  const from = (rows: string[][], rules: DimensionRule[] = []) =>
    linesFrom([['Type', 'Account', 'Debit', 'Credit', 'Branch'], ...rows].map((cells, i) => ({ number: i + 1, cells })), kept, dimensions, rules, subs)
  const good = from([['customer', 'c1', '5', ''], ['Bank account', 'USD1 City Bank 001', '', '5'], ['', '6100', '1', ''], ['G/L account', '6100', '', '1']])
  expect(good.problems).toEqual([])
  expect(good.lines.map((l) => [l.type, l.accountId])).toEqual([['customer', 6], ['bank', 8], ['', 6], ['', 6]])
  // Account 3 is the ledger account of the customers, so its rules count for them.
  const blocked: DimensionRule = { id: 1, accountId: 3, dimensionId: 3, document: null, rule: 'blocked', valueId: null }
  expect(from([['Customer', '6100', '1', ''], ['Customer', 'C2', '1', ''], ['', '1100', '1', ''], ['Member', 'C1', '1', ''], ['Customer', 'C1', '1', '', 'NBO']], [blocked]).problems).toEqual([
    'Row 2: there is no customer 6100.',
    'Row 3: C2 Juma Traders is switched off, so a journal cannot use it.',
    'Row 4: 1100 Customers is kept for each customer, so a journal cannot use it as a G/L account.',
    'Row 5: there is no type Member. Use G/L account, Customer, Supplier, Bank account.',
    'Row 6: this account takes no Branch.',
  ])
})

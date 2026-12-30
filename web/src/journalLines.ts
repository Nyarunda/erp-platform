import type { Account, Dimension, DimensionRule, JournalLine, SubAccounts } from './api'
import { emptyLine, ruleFor, toUnits } from './journals'
import { ledgerAccountOf, ledgerType, whyNot } from './subAccounts'
import type { Row } from './workbook'

export const maxLines = 500
const fields = { type: 'type', account: 'accountId', note: 'note', debit: 'debit', credit: 'credit', 'currency amount': 'currencyAmount' } as const

export interface Loaded {
  lines: JournalLine[]
  /** What is wrong, each with its row in Excel. With a problem, no line may be used. */
  problems: string[]
  /** Headings that mean nothing here. */
  unused: string[]
}

const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase()

/** Turns the rows of a sheet into journal lines. The first row that is not empty has the headings. */
export function linesFrom(rows: Row[], accounts: Account[], dimensions: Dimension[], rules: DimensionRule[], subs: SubAccounts): Loaded {
  const [top, ...rest] = rows.filter((r) => r.cells.some(Boolean))
  const out: Loaded = { lines: [], problems: [], unused: [] }
  const columns = (top?.cells ?? []).map((heading) => ({
    heading,
    field: fields[heading.toLowerCase() as keyof typeof fields],
    dimension: dimensions.find((d) => same(d.name, heading) || same(d.code, heading)),
  }))
  out.unused = columns.filter((c) => c.heading && !c.field && !c.dimension).map((c) => c.heading)
  const names = columns.filter((c) => c.field || c.dimension).map((c) => c.field ?? c.dimension!.name)
  if (new Set(names).size < names.length) out.problems.push('Two columns have the same heading.')
  if (!names.includes('accountId') || !names.includes('debit') || !names.includes('credit')) {
    out.problems.push('The first row needs the headings Account, Debit and Credit.')
  } else if (!rest.length) out.problems.push('There are no lines below the headings.')
  else if (rest.length > maxLines) out.problems.push(`There are ${rest.length} lines. A journal can have up to ${maxLines}.`)
  if (out.problems.length) return out

  for (const { number, cells } of rest) {
    const line = emptyLine()
    const wrong = (text: string) => out.problems.push(`Row ${number}: ${text}`)
    const typed = cells[columns.findIndex((c) => c.field === 'type')] ?? ''
    const type = [ledgerType, ...subs.types].find((t) => !typed || same(t.name, typed) || (t.code && same(t.code, typed)))
    if (type) line.type = type.code
    else wrong(`there is no type ${typed}. Use ${[ledgerType, ...subs.types].map((t) => t.name).join(', ')}.`)
    const given: { dimension: Dimension; id: number }[] = []
    for (const [i, { field, dimension }] of columns.entries()) {
      const text = cells[i] ?? ''
      if (!text || field === 'type') continue
      if (field === 'accountId' && line.type) {
        const found = subs.accounts.find((a) => a.type === line.type && (same(a.code, text) || same(`${a.code} ${a.name}`, text)))
        if (!found) wrong(`there is no ${type!.name.toLowerCase()} ${text}.`)
        else if (!found.active) wrong(`${found.code} ${found.name} is switched off, so a journal cannot use it.`)
        else line.accountId = found.id
      } else if (field === 'accountId') {
        if (!type) continue // the type is the problem
        const found = accounts.find((a) => same(a.code, text) || same(`${a.code} ${a.name}`, text))
        if (!found) wrong(`there is no account ${text}.`)
        else if (whyNot(found, subs)) wrong(`${found.code} ${found.name} is ${whyNot(found, subs)}, so a journal cannot use it${found.keptFor ? ' as a G/L account' : ''}.`)
        else line.accountId = found.id
      } else if (field === 'note') {
        if (text.length > 200) wrong('the note is longer than 200 characters.')
        line.note = text.replace(/\s+/g, ' ')
      } else if (field) {
        const units = toUnits(text)
        if (units === undefined) wrong(`${text} is not an amount such as 1250.50.`)
        else if (units) line[field] = text
      } else if (dimension) {
        const found = dimension.values.filter((v) => same(v.code, text) || same(v.name, text))
        const use = found.filter((v) => v.active && !v.group)
        if (use.length === 1) given.push({ dimension, id: use[0]!.id })
        else wrong(use.length ? `more than one ${dimension.name} is called ${text}. Use its code.` : `${text} is not a ${dimension.name} that a line can have.`)
      }
    }
    if (!cells[columns.findIndex((c) => c.field === 'accountId')]) wrong('there is no account.')
    if (!!line.debit === !!line.credit && !out.problems.some((p) => p.startsWith(`Row ${number}:`))) wrong('enter either a debit or a credit.')
    for (const { dimension, id } of given) {
      if (line.accountId && ruleFor(rules, accounts, ledgerAccountOf(line, accounts, subs)?.id ?? 0, dimension.id)?.rule === 'blocked') wrong(`this account takes no ${dimension.name}.`)
      line.valueIds.push(id)
    }
    out.lines.push(line)
  }
  return out
}

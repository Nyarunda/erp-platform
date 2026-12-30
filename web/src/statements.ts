import type { ReportProblem, ReportRow, Statement, StatementColumn, StatementLine, StatementPart } from './api'
import { cashFlowClasses, kinds } from './finance'
import { money, toUnits } from './journals'
import { dayBefore } from './periods'
import type { Cell, Sheet } from './workbook'

/** The words for the fixed choices of statements. The names on the left come from the server. */
export const statementTypes: Record<string, string> = {
  balance: 'Balance sheet',
  income: 'Income statement',
  cash: 'Cash flow statement',
  equity: 'Statement of changes in equity',
}

export const versionStatuses: Record<string, { name: string; badge?: string }> = {
  draft: { name: 'Draft', badge: 'badge-warning' },
  active: { name: 'In use', badge: 'badge-success' },
  retired: { name: 'Not in use' },
}

export const measures: Record<string, { name: string; hint: string }> = {
  movement: { name: 'Movement', hint: 'What was posted between the first and the last day of the column' },
  closing: { name: 'Balance at the end', hint: 'Everything up to the last day of the column' },
  opening: { name: 'Balance at the start', hint: 'Everything before the first day of the column' },
  this_year: { name: 'This year, not closed', hint: 'Everything since the fiscal year began, up to the last day' },
  earlier_years: { name: 'Earlier years, not closed', hint: 'Everything before the fiscal year began' },
}

export const columnPeriods: Record<string, string> = {
  period: 'The chosen period',
  previous: 'The period before',
  year_to_date: 'The year up to the chosen period',
  period_last_year: 'The same period last year',
  last_year_to_date: 'Last year up to the same period',
  last_year: 'The whole of last year',
  twelve_months: '12 months up to the chosen period',
}

export const comparisons: Record<string, string> = {
  previous: 'The period before',
  same_last_year: 'The same time last year',
  last_year: 'The end of last year',
}

/** What a row of accounts takes, in words. */
export function chosenWords(row: ReportRow, categoryName: (id: number) => string): string {
  return [
    row.categories.map(categoryName).join(', '),
    row.kinds.map((k) => kinds[k]).join(', '),
    row.cashFlow.length ? `cash flow ${row.cashFlow.map((c) => cashFlowClasses[c]).join(', ')}` : '',
  ].filter(Boolean).join('; ')
}

export const problemWords = (p: ReportProblem) => (p.accounts.length ? `${p.text.replace(/\.$/, '')}:` : p.text)

/** An amount as statements write it: (1,250.50) is below zero, and a dash is nil. */
export function figure(text: string | null, cents: boolean, percent = false): string {
  if (text === null) return ''
  const units = toUnits(text.replace('-', '')) ?? 0n
  if (!units && !percent) return '–'
  const words = percent ? `${money(units)}%` : cents ? money(units) : money(units).replace(/\.00$/, '')
  return text.startsWith('-') ? `(${words})` : words
}

/** Whether an amount has cents. Then every amount shows them. */
export const hasCents = (s: Statement) =>
  s.lines.some((l) => !l.percent && l.cells.some((part) => part.some((text, i) => text !== null && !s.columns[i]!.percent && (toUnits(text.replace('-', '')) ?? 0n) % 10_000n)))

/** Whether both sides of the proof are equal, everywhere. */
export const isProven = (s: Statement) => s.differences.length > 0 && s.differences.every((part) => part.every((d) => d === null || !toUnits(d.replace('-', ''))))

export const partName = (s: Statement, index: number) => (index ? s.parts[index]!.name : 'Total')

/** What to ask the ledger for the lines behind a figure. Nothing when the figure has no lines of its own. */
export function linesBehind(s: Statement, line: StatementLine, part: StatementPart, column: StatementColumn) {
  if (!line.measure || column.calculated || column.blank) return undefined
  const { from, to, yearStarts } = column
  const [first, last] = {
    movement: [from, to],
    closing: ['', to],
    opening: ['', dayBefore(from)],
    this_year: [yearStarts, to],
    earlier_years: ['', dayBefore(yearStarts)],
  }[line.measure]!
  return {
    report: String(s.definition.id), version: String(s.definition.version), row: line.row,
    ...(line.category === null ? {} : { category: String(line.category), own: String(line.own) }),
    from: first!, to: last!,
    ...(part.valueIds.length ? { value: part.valueIds.map(String) } : {}),
    ...(part.without === null ? {} : { without: String(part.without) }),
  }
}

/** The sheets of an Excel file: one for each part, with every column. The notes say what the figures leave out. */
export function sheetsOf(s: Statement, title: string[], notes: string[]): Sheet[] {
  const cents = hasCents(s)
  return s.parts.map((_, part) => {
    const words = (text: string, bold = false): Cell => ({ text, bold })
    const heads = [title[0]!, `${s.definition.name}${part || s.parts.length > 1 ? `: ${partName(s, part)}` : ''}`, ...title.slice(1), ...notes]
    return {
      name: s.parts.length > 1 ? partName(s, part) : s.definition.name,
      widths: [48, ...s.columns.map(() => 18)],
      rows: [
        ...heads.map((text, i) => [words(text, i < 2)]),
        [],
        [words(''), ...s.columns.map((c) => ({ text: c.label, bold: true, right: true }))],
        ...s.lines.map((l) => {
          const bold = l.style !== ''
          return [
            { text: l.label, bold, indent: l.depth },
            ...(l.style === 'heading' ? [] : l.cells[part]!.map((amount, i): Cell => {
              if (amount === null) return words('')
              return { number: amount, bold, format: l.percent || s.columns[i]!.percent ? 'percent' : cents ? 'cents' : 'whole', line: l.style !== '' }
            })),
          ]
        }),
      ],
    }
  })
}

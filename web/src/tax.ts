import type { TaxCode } from './api'

export const taxKinds: Record<string, { name: string; hint: string }> = {
  taxed: { name: 'Taxed', hint: 'Has a rate, which can also be 0%' },
  exempt: { name: 'Exempt', hint: 'Outside the tax, without a rate. It is still counted for the tax return' },
  reverse: { name: 'Reverse charge', hint: 'You owe the tax on a purchase yourself, and take it back at the same time' },
}

/** The two sides of tax, in the order that a page shows them. */
export const taxSides: Record<string, string> = { purchases: 'On purchases', sales: 'On sales' }

/** A rate such as 16%, or nothing when there is none. */
export const taxRateText = (rate: string | null) => (rate === null ? '' : `${rate}%`)

/** The rate on a date: the last one that has started. */
export const rateOn = (code: TaxCode, date: string) => code.rates.findLast((r) => r.from <= date)

/** Why a journal line cannot use a code, or nothing when it can. The server checks the same. */
export function whyNotTax(code: TaxCode | undefined, side: string, date: string): string | undefined {
  if (!code) return 'choose a tax code'
  if (!code.active) return `the tax code ${code.code} is switched off`
  if (code.kind === 'reverse' && side === 'sales') return `the tax code ${code.code} counts only for purchases`
  if (code.kind === 'taxed' && !(side === 'sales' ? code.outputAccountId : code.inputAccountId)) return `the tax code ${code.code} has no account for tax on ${side}`
  if (code.kind !== 'exempt' && date && !rateOn(code, date)) return `the tax code ${code.code} has no rate on this date`
  return undefined
}

export const taxGroupKinds: Record<string, string> = { party: 'Customers and suppliers', item: 'Goods and services' }

export const roundings: Record<string, string> = { line: 'On each line', document: 'On the total of each tax code' }

/** The strongest rule first: more conditions, and then a higher priority. The server decides in the same order. */
export const strongestFirst = <T extends { priority: number }>(rules: T[], conditions: (rule: T) => unknown[]): T[] => {
  const count = (r: T) => conditions(r).filter((c) => c !== null).length
  return [...rules].sort((a, b) => count(b) - count(a) || b.priority - a.priority)
}

export const priorityHint = 'Decides between rules with equally many conditions. The highest wins, from 0 to 99'

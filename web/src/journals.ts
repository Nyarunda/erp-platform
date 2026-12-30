import type { Account, Combination, Dimension, DimensionRule, Draft, JournalLine, Sides, Value } from './api'

// Amounts are whole numbers of ten-thousandths, never floating point, so that sums are exact.
const decimals = 4

/**
 * Reads an amount such as 1250.5 or 1,250.50. Gives undefined for anything else, also for 1,50:
 * reading that as 150 would be wrong for someone who writes a comma before the cents.
 */
export function toUnits(text: string): bigint | undefined {
  const found = /^(\d{1,20}|\d{1,3}(?:,\d{3}){1,6})(?:\.(\d{1,4}))?$/.exec(text.trim())
  if (!found) return undefined
  return BigInt(found[1]!.replaceAll(',', '') + (found[2] ?? '').padEnd(decimals, '0'))
}

/** Writes an amount such as 1,250.50. It has more than two decimals only when it needs them. */
export function money(units: bigint): string {
  const digits = (units < 0n ? -units : units).toString().padStart(decimals + 1, '0')
  const whole = digits.slice(0, -decimals).replace(/\B(?=(\d{3})+$)/g, ',')
  return `${units < 0n ? '-' : ''}${whole}.${digits.slice(-decimals).replace(/0{1,2}$/, '')}`
}

/** An amount from the server, such as -1250.5, in the form that people read. */
export function shown(text: string): string {
  const units = toUnits(text.replace('-', ''))
  return units === undefined ? text : money(text.startsWith('-') ? -units : units)
}

/** An amount for a column, which stays empty for nil. */
export const amountOrNothing = (text: string) => (toUnits(text) ? shown(text) : '')

/** A balance such as 1,250.50 Dr, where Dr is a debit and Cr a credit. */
export const balanceText = (b: Sides) => (toUnits(b.debit) ? `${shown(b.debit)} Dr` : toUnits(b.credit) ? `${shown(b.credit)} Cr` : money(0n))

/** The form that the server reads, or the text as it is when it is not an amount. */
export const plain = (text: string) => (toUnits(text) === undefined ? text.trim() : text.trim().replaceAll(',', ''))

export const emptyLine = (): JournalLine => ({ type: '', accountId: 0, note: '', debit: '', credit: '', currencyAmount: '', valueIds: [], tax: null })

export const isEmpty = (l: JournalLine) => !l.accountId && !l.note && !l.debit && !l.credit && !l.currencyAmount

/** Debit minus credit. An amount that cannot be read counts as nil. */
export const net = (l: JournalLine) => (toUnits(l.debit) ?? 0n) - (toUnits(l.credit) ?? 0n)

export const sum = (amounts: bigint[]) => amounts.reduce((total, a) => total + a, 0n)

export const draftName = (d: Draft) => d.description || 'Draft without a description'
export const draftTotal = (d: Draft) => money(sum(d.lines.map((l) => toUnits(l.debit) ?? 0n)))

/**
 * The rule for a dimension on a journal line: that of the account, else that of the nearest group, else
 * that of the company. At each of these, a rule for journals only comes before one for all documents.
 */
export function ruleFor(rules: DimensionRule[], accounts: Account[], accountId: number, dimensionId: number) {
  const own = rules
    .filter((r) => r.dimensionId === dimensionId && (r.document === null || r.document === 'journal'))
    .sort((a, b) => Number(a.document === null) - Number(b.document === null))
  for (let at: number | null | undefined = accountId; at; at = accounts.find((a) => a.id === at)?.parentId) {
    const found = own.find((r) => r.accountId === at)
    if (found) return found
  }
  return own.find((r) => r.accountId === null)
}

/** The names of two values that may not be used together, if there are any among these. */
export function notTogether(combinations: Combination[], dimensions: Dimension[], valueIds: number[]): [string, string] | undefined {
  const chosen = (dimensionId: number, valueId: number | null): Value | undefined => {
    const values = dimensions.find((d) => d.id === dimensionId)?.values ?? []
    const found = values.find((v) => valueIds.includes(v.id))
    for (let at = found; at; at = values.find((v) => v.id === at!.parentId)) if (valueId === null || at.id === valueId) return found
    return undefined
  }
  for (const c of combinations) {
    const first = chosen(c.firstDimensionId, c.firstValueId)
    const second = chosen(c.secondDimensionId, c.secondValueId)
    if (first && second) return [first.name, second.name]
  }
  return undefined
}

/** The words for each rule. The names on the left come from the server. */
export const ruleWords: Record<string, { name: string; hint: string }> = {
  required: { name: 'Required', hint: 'A line must have a value' },
  default: { name: 'Default', hint: 'A line without a value gets this one' },
  within: { name: 'Within', hint: 'A line must have this value, or one inside it' },
  blocked: { name: 'Blocked', hint: 'A line must not have a value' },
  optional: { name: 'Optional', hint: 'No rule here, also when a group above has one' },
}

/** A name for one request. A repeated request with the same key posts once. */
export const newKey = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('')

/** Today where the user is, such as 2026-07-01. */
export function today(): string {
  const now = new Date()
  return [now.getFullYear(), now.getMonth() + 1, now.getDate()].map((n) => String(n).padStart(2, '0')).join('-')
}

/** Today in a time zone, such as Africa/Nairobi. */
export function todayIn(timeZone: string): string {
  const parts = new Intl.DateTimeFormat('en', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date())
  return ['year', 'month', 'day'].map((type) => parts.find((p) => p.type === type)!.value).join('-')
}

const words = new Intl.DateTimeFormat('en', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })

/** A date in words, such as 1 Jul 2026. */
export const dayName = (date: string) => {
  const parts = Object.fromEntries(words.formatToParts(new Date(date)).map((p) => [p.type, p.value]))
  return `${parts.day} ${parts.month} ${parts.year}`
}

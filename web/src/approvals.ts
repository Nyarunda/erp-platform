import type { Approval, Conditions, Dimension, Named } from './api'
import { shown } from './journals'

export const approvalStatuses: Record<string, { name: string; badge?: string }> = {
  waiting: { name: 'Waiting for approval', badge: 'badge-warning' },
  approved: { name: 'Approved', badge: 'badge-success' },
  rejected: { name: 'Rejected', badge: 'badge-destructive' },
  withdrawn: { name: 'Withdrawn' },
  outdated: { name: 'Changed since, send again', badge: 'badge-warning' },
  finished: { name: 'Finished', badge: 'badge-success' },
}

const time = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' })
export const timeName = (at: string) => time.format(new Date(at))

const day = 24 * 60 * 60 * 1000
export function waitedFor(since: string): string {
  const days = Math.floor((Date.now() - Date.parse(since)) / day)
  return days < 1 ? 'since today' : days === 1 ? 'for 1 day' : `for ${days} days`
}

export const amountOf = (a: Approval) => `${a.currency} ${shown(a.amount)}`

/** Conditions in words, such as 'from 50,000.00, in Coast'. */
export function conditionWords(c: Conditions, dimensions: Dimension[], roles: Named[]): string {
  const value = dimensions.flatMap((d) => d.values.map((v) => ({ id: v.id, text: `${d.name} ${v.name}` }))).find((v) => v.id === c.valueId)
  return [
    c.amountFrom && `from ${shown(c.amountFrom)}`,
    c.amountBelow && `below ${shown(c.amountBelow)}`,
    c.valueId && (value?.text ?? 'one dimension value'),
    c.senderRoleId && `sent by ${roles.find((r) => r.id === c.senderRoleId)?.name}`,
  ].filter(Boolean).join(', ')
}

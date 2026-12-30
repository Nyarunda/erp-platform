import type { Account, JournalLine, SubAccounts } from './api'

/** What a line can name: a ledger account, a customer and so on. */
export interface Choice {
  id: number
  code: string
  name: string
}

/** The type of a line on a ledger account. It is empty in the code. */
export const ledgerType = { code: '', name: 'G/L account' }

export const noSubAccounts: SubAccounts = { types: [], groups: [], accounts: [] }

/** The ledger account that a line posts to: its own, or that of the group of its customer. */
export function ledgerAccountOf(l: Pick<JournalLine, 'type' | 'accountId'>, accounts: Account[], subs: SubAccounts): Account | undefined {
  if (!l.type) return accounts.find((a) => a.id === l.accountId)
  const sub = subs.accounts.find((a) => a.id === l.accountId && a.type === l.type)
  const group = subs.groups.find((g) => g.id === sub?.groupId)
  return accounts.find((a) => a.id === group?.accountId)
}

/** Why a journal cannot use a ledger account by itself, or nothing when it can. */
export function whyNot(a: Account, subs: SubAccounts): string | undefined {
  if (a.group) return 'a group'
  if (a.keptFor) return `kept for each ${subs.types.find((t) => t.code === a.keptFor)?.name.toLowerCase() ?? 'account of a type'}`
  if (a.control) return 'a control account'
  return a.active ? undefined : 'switched off'
}

/** Everything of a type that a new line can use. */
export const choicesOf = (type: string, accounts: Account[], subs: SubAccounts): Choice[] =>
  type ? subs.accounts.filter((a) => a.type === type && a.active) : accounts.filter((a) => !whyNot(a, subs))

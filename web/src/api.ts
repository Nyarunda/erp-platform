/** An answer that says why a request was refused, in words for the user. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message)
  }
}

let onSignedOut = () => {}

/** Runs when the server says that the session has ended. */
export function whenSignedOut(run: () => void) {
  onSignedOut = run
}

const noAnswer = 'The system does not answer. Check your connection and try again.'

export async function call<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  let response: Response
  let answer: unknown
  try {
    response = await fetch(`/api/${path}`, {
      method,
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(20_000),
    })
    answer = response.status === 204 ? undefined : await response.json()
  } catch {
    throw new ApiError(0, noAnswer)
  }
  if (!response.ok) {
    // A wrong password is also 401, but there is no session to end.
    if (response.status === 401 && path !== 'sign-in') onSignedOut()
    throw new ApiError(response.status, (answer as { error?: string }).error ?? noAnswer)
  }
  return answer as T
}

export interface Company {
  id: number
  code: string
  name: string
  currency: string
}

export interface Me {
  organisation: string
  userId: number
  name: string
  email: string
  /** Held for the whole organisation. */
  permissions: string[]
  companies: (Company & { permissions: string[] })[]
}

export interface Role {
  id: number
  name: string
  administrator: boolean
  permissions: string[]
}

export interface Assignment {
  roleId: number
  /** Empty means all companies. */
  companyId: number | null
  /** Limits the role to a dimension value and everything in it. Empty means no limit. */
  valueId: number | null
}

export interface User {
  id: number
  email: string
  name: string
  active: boolean
  setUp: boolean
  roles: Assignment[]
}

export interface Setup {
  organisation: string
  organisationCode: string
  name: string
  email: string
  secret: string
  address: string
}

export interface Category {
  id: number
  code: string
  name: string
  parentId: number | null
  kind: string
  cashFlowClass: string | null
  ifrs18Class: string | null
}

export interface Account {
  id: number
  code: string
  name: string
  parentId: number | null
  group: boolean
  categoryId: number
  type: string
  /** Empty means the company's currency. */
  currency: string | null
  active: boolean
  control: boolean
}

export interface Value {
  id: number
  dimensionId: number
  code: string
  name: string
  parentId: number | null
  group: boolean
  active: boolean
}

export interface Dimension {
  id: number
  code: string
  name: string
  /** Its place on lines. Empty: shown only when needed. */
  column: number | null
  companyIds: number[]
  values: Value[]
}

/** Two values that may not be on one line. A group stands for everything in it, and no value for any value. */
export interface Combination {
  id: number
  firstDimensionId: number
  firstValueId: number | null
  secondDimensionId: number
  secondValueId: number | null
}

/** Dates are text, such as 2026-07-01. */
export interface Period {
  id: number
  number: number
  starts: string
  ends: string
  /** future, open, adjusting or closed */
  status: string
}

export interface FiscalYear {
  id: number
  starts: string
  ends: string
  periods: Period[]
}

/** What a user types in a journal. In a draft any part can be missing. Amounts are text, such as 1250.50. */
export interface JournalText {
  date: string
  reference: string
  description: string
  lines: JournalLine[]
}

export interface JournalLine {
  /** 0 when no account is chosen yet. */
  accountId: number
  note: string
  debit: string
  credit: string
  /** Only for an account in another currency than the company's. */
  currencyAmount: string
  valueIds: number[]
}

export interface NewDraft extends JournalText {
  /** The batch it is in, if any. */
  batchId: number | null
}

export interface JournalBatch {
  id: number
  name: string
}

/** A journal to start from. It has no date. */
export interface JournalTemplate extends JournalText {
  id: number
  name: string
}

export interface Draft extends NewDraft {
  id: number
  version: number
  savedAt: string
  savedBy: string
}

export interface JournalRef {
  id: number
  number: string
}

export interface Journal extends JournalRef {
  date: string
  adjustment: boolean
  reference: string
  description: string
  total: string
  /** False when the user may not see every line. */
  complete: boolean
  postedAt: string
  postedBy: string | null
  reverses: JournalRef | null
  reversedBy: JournalRef | null
  /** Empty in a list. */
  entries: Entry[]
}

export interface Entry {
  line: number
  accountId: number
  account: string
  note: string
  debit: string
  credit: string
  currency: string
  currencyAmount: string
  /** Added by the system to balance a branch. */
  automatic: boolean
  values: { id: number; dimension: string; column: number | null; code: string; name: string }[]
}

/** An amount in the debit and the credit column. */
export interface Sides {
  debit: string
  credit: string
}

/** The balance before a range, what was posted in it and the balance after it. */
export interface Amounts {
  opening: Sides
  movement: Sides
  closing: Sides
}

export interface BalanceRow extends Amounts {
  id: number
  code: string
  name: string
  parentId: number | null
  /** A group has the net balance of everything inside it. */
  group: boolean
}

export interface TrialBalance {
  rows: BalanceRow[]
  /** Of the accounts, not of the groups. */
  total: Amounts
  /** False when the user's access is limited. */
  complete: boolean
}

export interface LedgerLine {
  batchId: number
  line: number
  date: string
  document: string
  /** The batch can be opened as a journal. */
  journal: boolean
  reference: string
  description: string
  note: string
  account: string
  values: Entry['values']
  debit: string
  credit: string
  /** After this line. */
  balance: Sides
  currency: string
  currencyAmount: string
}

export interface Ledger extends Amounts {
  lines: LedgerLine[]
  /** To ask for the lines after these. Empty when there are no more. */
  next: string
  /** False when the user's access is limited. */
  complete: boolean
}

export interface DimensionRule {
  id: number
  /** An account or a group. Empty means all accounts. */
  accountId: number | null
  dimensionId: number
  /** required, default, blocked, within or optional */
  rule: string
  valueId: number | null
}

export interface PostingRules {
  balancing: { dimensionId: number; clearingAccountId: number } | null
  journalLimit: string | null
  /** Whether the company has postings. */
  posted: boolean
  rules: DimensionRule[]
}

export interface Activity {
  id: number
  at: string
  user: string | null
  action: string
  detail: string
}

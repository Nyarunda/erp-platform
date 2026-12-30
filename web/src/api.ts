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
  /** The type that every line on it must name, such as customer. Empty for most accounts. */
  keptFor: string
}

/** A type of account on a journal line that has its detail below a ledger account, such as a customer. */
export interface SubType {
  code: string
  name: string
  plural: string
  /** The types of ledger account that its groups can use. */
  accountTypes: string[]
  /** Its accounts can have a tax group. */
  taxed: boolean
}

/** Says which ledger account its customers, suppliers or others post to. */
export interface PostingGroup {
  id: number
  type: string
  name: string
  accountId: number
}

/** One customer, supplier, bank account or other account with a type. */
export interface SubAccount {
  id: number
  type: string
  groupId: number
  code: string
  name: string
  active: boolean
  /** What it has in common with others for tax, such as exports. */
  taxGroupId: number | null
}

export interface SubAccounts {
  types: SubType[]
  groups: PostingGroup[]
  accounts: SubAccount[]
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
  /** Empty for a ledger account, or else what the account is, such as customer. */
  type: string
  /** 0 when no account is chosen yet. */
  accountId: number
  note: string
  debit: string
  credit: string
  /** Only for an account in another currency than the company's. */
  currencyAmount: string
  valueIds: number[]
  /** Its amount includes this tax. Only on a ledger account. */
  tax: LineTax | null
}

export interface LineTax {
  codeId: number
  /** sales or purchases */
  side: string
}

export interface TaxRate {
  from: string
  /** In percent, as text. */
  rate: string
  /** How much of the tax on purchases comes back, in percent. The rest is part of the cost. */
  recoverable: string
}

export interface TaxCode {
  id: number
  code: string
  name: string
  /** taxed, exempt or reverse */
  kind: string
  outputAccountId: number | null
  inputAccountId: number | null
  active: boolean
  /** Oldest first. */
  rates: TaxRate[]
}

/** Which tax code counts for a document. An empty group fits all, and an empty code means no tax. */
export interface TaxRule {
  id: number
  side: string
  partyGroupId: number | null
  itemGroupId: number | null
  priority: number
  taxCodeId: number | null
}

export interface TaxSetup {
  /** line or document */
  rounding: string
  codes: TaxCode[]
  rules: TaxRule[]
}

export interface TaxGroup {
  id: number
  /** party for customers and suppliers, item for goods and services */
  kind: string
  code: string
  name: string
}

/** A category of goods and services. */
export interface ItemCategory {
  id: number
  code: string
  name: string
  taxGroupId: number | null
}

/** What all companies share. */
export interface ItemSetup {
  taxGroups: TaxGroup[]
  categories: ItemCategory[]
}

export interface DocumentType {
  code: string
  name: string
  /** The type of account it is for, such as customer. */
  party: string
  side: string
  /** What its lines are, such as income. Empty when its lines name their accounts. */
  role: string
  credit: boolean
}

export interface LineRole {
  code: string
  name: string
  party: string
  /** The kinds of account that fit. */
  kinds: string[]
}

/** Which account a line of a document posts to. An empty condition fits everything. */
export interface AccountRule {
  id: number
  role: string
  document: string | null
  groupId: number | null
  categoryId: number | null
  valueId: number | null
  priority: number
  accountId: number
}

export interface AccountRules {
  documents: DocumentType[]
  roles: LineRole[]
  rules: AccountRule[]
}

/** A line that a document would post, and why. A debit is positive. */
export interface BuiltLine {
  accountName: string
  /** The customer or supplier, on its own line. */
  party: string
  amount: string
  why: string
  values: number[] | null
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
  /** The newest request for approval, if it was ever sent. */
  approval: { requestId: number; status: string } | null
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
  /** The customer, supplier or other account behind it, if any. */
  sub: { type: string; typeName: string; id: number; code: string; name: string } | null
  note: string
  debit: string
  credit: string
  currency: string
  currencyAmount: string
  /** Added by the system to balance a branch. */
  automatic: boolean
  tax: (LineTax & {
    code: string
    kind: string
    /** Empty when exempt. */
    rate: string | null
    /** The amount before its tax was taken out. A debit is positive. */
    typed: string
  }) | null
  /** The line whose tax this is. */
  taxOf: number | null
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
  /** The customer, supplier or other account behind it. Empty when there is none. */
  sub: string
  values: Entry['values']
  debit: string
  credit: string
  /** After this line. */
  balance: Sides
  currency: string
  currencyAmount: string
}

export interface Ledger extends Amounts {
  /** When it is the ledger of one customer, supplier or other account with a type. */
  sub: { typeName: string; name: string; accountId: number } | null
  /** The name of the figure, when it is the lines behind one of a statement. */
  figure: string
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
  /** The kind of document it is for. Empty means all. */
  document: string | null
  /** required, default, blocked, within or optional */
  rule: string
  valueId: number | null
}

export interface PostingRules {
  balancing: { dimensionId: number; clearingAccountId: number } | null
  journalLimit: string | null
  /** The time zone in which a date after today is refused, or null when later dates are fine. */
  todayIn: string | null
  /** Whether the company has postings. */
  posted: boolean
  rules: DimensionRule[]
  documents: DocumentType[]
}

export interface Activity {
  id: number
  at: string
  user: string | null
  action: string
  detail: string
}

/** An earlier journal with the same reference. */
export interface UsedReference extends JournalRef {
  date: string
}

export interface Named {
  id: number
  name: string
}

/** Limits an approval flow or a step to some documents. An empty one always fits. */
export interface Conditions {
  amountFrom: string | null
  amountBelow: string | null
  valueId: number | null
  senderRoleId: number | null
}

/** A user, a role, or the manager of the sender when both are empty. */
export interface Approver {
  userId: number | null
  roleId: number | null
  /** Joins when the step has waited this many days. */
  afterDays: number
}

export interface FlowStep extends Conditions {
  name: string
  needed: number
  remindDays: number | null
  approvers: Approver[]
}

export interface Flow extends Conditions {
  id: number
  kind: string
  name: string
  active: boolean
  allowOwn: boolean
  /** Empty means all companies. */
  companyId: number | null
  steps: FlowStep[]
}

export interface ApprovalSetup {
  kinds: { code: string; name: string }[]
  flows: Flow[]
  users: (Named & { active: boolean; managerId: number | null })[]
  roles: Named[]
}

export interface Approval {
  id: number
  kind: string
  kindName: string
  companyId: number
  company: string
  /** The number of the document in its own part of the system. */
  document: string
  title: string
  amount: string
  currency: string
  note: string
  flow: string
  sender: string
  sentAt: string
  status: string
  /** The step that waits, or the last one. The first is 1. */
  step: number
  stepSince: string
  endedAt: string | null
  /** The number of the finished document. */
  result: string
  steps: ApprovalStep[]
  mayAnswer: boolean
  /** The user you answer for, if it is not for yourself. */
  answersFor: string
  mayWithdraw: boolean
  mayAdd: boolean
  /** Nobody can answer it now. */
  stuck: boolean
  /** Empty in a list. */
  picture: { facts: { label: string; value: string }[]; columns: { name: string; number: boolean }[]; rows: string[][] } | null
}

export interface ApprovalStep {
  name: string
  needed: number
  remindDays: number | null
  approvers: { name: string; role: boolean; afterDays: number }[]
  answers: { user: string; for: string; approved: boolean; comment: string; at: string }[]
  passes: { from: string; to: string; reason: string; at: string }[]
}

export interface Absence {
  id: number
  userId: number
  user: string
  substituteId: number
  substitute: string
  startsAt: string
  endsAt: string
}

export interface Notification {
  id: number
  at: string
  title: string
  detail: string
  /** A page of this system. */
  link: string
  read: boolean
}

/** The definition of a statement, for all companies. */
export interface Report {
  id: number
  name: string
  /** balance, income, cash or equity. */
  statement: string
  /** It can be copied, but not changed. */
  standard: boolean
  /** Newest first. The status is draft, active or retired. */
  versions: { version: number; status: string; savedAt: string; savedBy: string }[]
}

export interface ReportRow {
  code: string
  label: string
  /** heading, accounts or formula. */
  type: string
  categories: number[]
  kinds: string[]
  cashFlow: string[]
  measure: string
  reverse: boolean
  split: boolean
  memo: boolean
  formula: string
  percent: boolean
  hidden: boolean
  hideNil: boolean
  style: string
}

export interface ReportColumn {
  code: string
  label: string
  /** Empty for a calculated column. */
  period: string
  formula: string
  percent: boolean
}

export interface ReportLayout {
  rows: ReportRow[]
  columns: ReportColumn[]
  proof: { left: string; right: string }
}

export interface ReportProblem {
  text: string
  accounts: string[]
}

/** One version of a definition. */
export interface Definition {
  id: number
  name: string
  statement: string
  standard: boolean
  version: number
  status: string
  revision: number
  layout: ReportLayout
  problems: ReportProblem[]
}

export interface StatementColumn {
  code: string
  label: string
  calculated: boolean
  percent: boolean
  /** The company has no periods for it. */
  blank: boolean
  from: string
  to: string
  yearStarts: string
}

/** The total, one value of the split, or what has no value. */
export interface StatementPart {
  name: string
  valueIds: number[]
  without: number | null
}

export interface StatementLine {
  row: string
  label: string
  depth: number
  /** heading, empty, subtotal or total. */
  style: string
  /** Which amount of the accounts it shows. Empty when it has no lines of its own. */
  measure: string
  category: number | null
  own: boolean
  percent: boolean
  /** For each part and column. A blank is null. */
  cells: (string | null)[][]
}

export interface Statement {
  definition: { id: number; name: string; statement: string; version: number; status: string }
  /** With any of these there are no lines, except for a draft. */
  problems: ReportProblem[]
  columns: StatementColumn[]
  /** The first is the total. */
  parts: StatementPart[]
  lines: StatementLine[]
  differences: (string | null)[][]
  closed: boolean
  complete: boolean
  /** What it can be compared with. */
  compares: string[]
}

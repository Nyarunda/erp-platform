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
  companyIds: number[]
  values: Value[]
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

export interface Activity {
  id: number
  at: string
  user: string | null
  action: string
  detail: string
}

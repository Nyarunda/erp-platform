/** The words for the fixed choices in the finance setup. The names on the left come from the server. */
export const kinds: Record<string, string> = {
  asset: 'Asset',
  liability: 'Liability',
  equity: 'Equity',
  income: 'Income',
  expense: 'Expense',
}

export const cashFlowClasses: Record<string, string> = {
  cash: 'Cash itself',
  operating: 'Operating',
  investing: 'Investing',
  financing: 'Financing',
}

export const ifrs18Classes: Record<string, string> = {
  operating: 'Operating',
  investing: 'Investing',
  financing: 'Financing',
  income_tax: 'Income tax',
  discontinued: 'Discontinued',
}

/** Each type with the kinds of category it fits. The server makes the real check. */
export const accountTypes: Record<string, { name: string; kinds: string[] }> = {
  general: { name: 'General', kinds: Object.keys(kinds) },
  bank: { name: 'Bank', kinds: ['asset', 'liability'] },
  cash: { name: 'Cash', kinds: ['asset'] },
  receivable: { name: 'Receivable', kinds: ['asset'] },
  payable: { name: 'Payable', kinds: ['liability'] },
  inventory: { name: 'Inventory', kinds: ['asset'] },
  received_not_invoiced: { name: 'Goods received not invoiced', kinds: ['liability'] },
  fixed_asset: { name: 'Fixed asset', kinds: ['asset'] },
  accumulated_depreciation: { name: 'Accumulated depreciation', kinds: ['asset'] },
  tax: { name: 'Tax', kinds: ['asset', 'liability'] },
}

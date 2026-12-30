/** The words for each permission. The names on the left come from the server. */
export const permissionLabels: Record<string, { name: string; hint: string }> = {
  'companies.manage': { name: 'Manage companies', hint: 'Add and change companies' },
  'users.manage': { name: 'Manage users', hint: 'Add users, set their roles, switch them off and reset their sign-in' },
  'roles.manage': { name: 'Manage roles', hint: 'Add, change and remove roles' },
  'accounts.view': { name: 'See accounts and dimensions', hint: 'Read accounts, categories and dimensions. Can be limited to one company, or to one branch or other value' },
  'accounts.manage': { name: 'Manage accounts', hint: 'Add, change and remove accounts. Can be limited to one company' },
  'dimensions.manage': { name: 'Manage categories and dimensions', hint: 'Add, change and remove categories, dimensions and their values' },
  'periods.view': { name: 'See fiscal years and periods', hint: 'Read which periods are open or closed. Can be limited to one company, or to one branch or other value' },
  'periods.manage': { name: 'Manage fiscal years and periods', hint: 'Add years, and open, adjust and close periods. Can be limited to one company' },
  'periods.reopen': { name: 'Reopen closed periods', hint: 'Reopen the latest closed period, with a reason. Can be limited to one company' },
  'journals.view': { name: 'See journals', hint: 'Read posted journals. Can be limited to one company, or to one branch or other value' },
  'journals.post': { name: 'Post journals', hint: 'Post and reverse journals, and keep drafts. Can be limited to one company, or to one branch or other value' },
  'journals.adjust': { name: 'Post adjustments', hint: 'Also post in a period that is set to adjusting. Can be limited to one company, or to one branch or other value' },
  'posting.manage': { name: 'Manage finance setup', hint: 'Set the balancing dimension, the largest journal, the dimension rules, the groups of customers, suppliers and bank accounts, the tax codes, the account rules and the journal templates. Can be limited to one company, and then without the lists that all companies share' },
  'subaccounts.manage': { name: 'Manage customers, suppliers and bank accounts', hint: 'Add, change and remove them. Everyone who may see accounts can read them. Can be limited to one company' },
  'ledger.view': { name: 'See the ledger', hint: 'Read the trial balance and the ledger lines of every account. Can be limited to one company, or to one branch or other value' },
  'reports.view': { name: 'See statements', hint: 'Read the balance sheet, the income statement and the other statements. Opening the lines behind a figure also needs See the ledger. Can be limited to one company, or to one branch or other value' },
  'reports.manage': { name: 'Manage statements', hint: 'Copy and change the setup of statements, for all companies' },
  'approvals.view': { name: 'See all approvals', hint: 'Read every request for approval and its answers. Can be limited to one company' },
  'approvals.manage': { name: 'Manage approvals', hint: 'Set who approves what, set substitutes for others, and add an approver to a request. Includes seeing all approvals' },
  'activity.view': { name: 'See activity', hint: 'Read who signed in and who changed access or setup' },
}

export const permissionNames = (permissions: string[]) =>
  permissions.map((p) => permissionLabels[p]?.name ?? p).join(', ')

/** The words for each permission. The names on the left come from the server. */
export const permissionLabels: Record<string, { name: string; hint: string }> = {
  'companies.manage': { name: 'Manage companies', hint: 'Add and change companies' },
  'users.manage': { name: 'Manage users', hint: 'Add users, set their roles, switch them off and reset their sign-in' },
  'roles.manage': { name: 'Manage roles', hint: 'Add, change and remove roles' },
  'accounts.view': { name: 'See accounts and dimensions', hint: 'Read accounts, categories and dimensions. Can be limited to one company, or to one branch or other value' },
  'accounts.manage': { name: 'Manage accounts', hint: 'Add, change and remove accounts. Can be limited to one company' },
  'dimensions.manage': { name: 'Manage categories and dimensions', hint: 'Add, change and remove categories, dimensions and their values' },
  'activity.view': { name: 'See activity', hint: 'Read who signed in and who changed access or setup' },
}

export const permissionNames = (permissions: string[]) =>
  permissions.map((p) => permissionLabels[p]?.name ?? p).join(', ')

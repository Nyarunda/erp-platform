/** The words for each permission. The names on the left come from the server. */
export const permissionLabels: Record<string, { name: string; hint: string }> = {
  'companies.manage': { name: 'Manage companies', hint: 'Add and change companies' },
  'users.manage': { name: 'Manage users', hint: 'Add users, set their roles, switch them off and reset their sign-in' },
  'roles.manage': { name: 'Manage roles', hint: 'Add, change and remove roles' },
  'activity.view': { name: 'See activity', hint: 'Read who signed in and who changed access' },
}

export const permissionNames = (permissions: string[]) =>
  permissions.map((p) => permissionLabels[p]?.name ?? p).join(', ')

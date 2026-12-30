import { BadgeCheck, BookOpen, Building2, CalendarDays, ChartNoAxesGantt, FileSpreadsheet, History, House, Landmark, Layers, ListTree, NotebookPen, Scale, Settings, ShieldCheck, Stamp, Store, Truck, UserRoundCheck, Users } from '@lucide/vue'
import type { Component } from 'vue'
import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import AccountRulesPage from './pages/AccountRulesPage.vue'
import AccountsPage from './pages/AccountsPage.vue'
import ActivityPage from './pages/ActivityPage.vue'
import ApprovalPage from './pages/ApprovalPage.vue'
import ApprovalSetupPage from './pages/ApprovalSetupPage.vue'
import ApprovalsPage from './pages/ApprovalsPage.vue'
import CategoriesPage from './pages/CategoriesPage.vue'
import CompaniesPage from './pages/CompaniesPage.vue'
import DimensionsPage from './pages/DimensionsPage.vue'
import FinanceSetupPage from './pages/FinanceSetupPage.vue'
import HomePage from './pages/HomePage.vue'
import JournalPage from './pages/JournalPage.vue'
import JournalsPage from './pages/JournalsPage.vue'
import LedgerPage from './pages/LedgerPage.vue'
import NewJournalPage from './pages/NewJournalPage.vue'
import NotFoundPage from './pages/NotFoundPage.vue'
import NotificationsPage from './pages/NotificationsPage.vue'
import PeriodsPage from './pages/PeriodsPage.vue'
import RolesPage from './pages/RolesPage.vue'
import SetUpPage from './pages/SetUpPage.vue'
import SignInPage from './pages/SignInPage.vue'
import StatementEditorPage from './pages/StatementEditorPage.vue'
import StatementSetupPage from './pages/StatementSetupPage.vue'
import StatementsPage from './pages/StatementsPage.vue'
import StatusPage from './pages/StatusPage.vue'
import SubAccountsPage from './pages/SubAccountsPage.vue'
import SubstitutesPage from './pages/SubstitutesPage.vue'
import TaxPage from './pages/TaxPage.vue'
import TrialBalancePage from './pages/TrialBalancePage.vue'
import UsersPage from './pages/UsersPage.vue'
import { useSession } from './stores/session'

/** The parts of the menu, in order. Add one when its first page is built. */
export const menuGroups = ['', 'Finance', 'Set-up'] as const
export type MenuGroup = (typeof menuGroups)[number]

declare module 'vue-router' {
  interface RouteMeta {
    /** Works without signing in. */
    open?: boolean
    /** Leave the page out without this permission in at least one company. */
    permission?: string
    /** The name in the menu. */
    menu?: string
    /** The part of the menu it is in. Without one it stands at the top. */
    group?: MenuGroup
    icon?: Component
    /** Shown without the menu and top bar, also when signed in. */
    bare?: boolean
    /** Uses the whole window, without a margin. */
    full?: boolean
  }
}

export const routes: RouteRecordRaw[] = [
  { path: '/', component: HomePage, meta: { menu: 'Home', icon: House } },
  { path: '/approvals', component: ApprovalsPage, meta: { menu: 'Approvals', icon: BadgeCheck } },
  { path: '/approvals/:id(\\d+)', component: ApprovalPage },
  { path: '/substitutes', component: SubstitutesPage, meta: { menu: 'Substitutes', icon: UserRoundCheck } },
  { path: '/notifications', component: NotificationsPage },
  { path: '/journals', component: JournalsPage, meta: { menu: 'Journals', group: 'Finance', icon: NotebookPen, permission: 'journals.view' } },
  { path: '/journals/new', component: NewJournalPage, meta: { permission: 'journals.post' } },
  { path: '/journals/:id(\\d+)', component: JournalPage, meta: { permission: 'journals.view' } },
  { path: '/statements', component: StatementsPage, meta: { menu: 'Statements', group: 'Finance', icon: FileSpreadsheet, permission: 'reports.view' } },
  { path: '/statement-setup', component: StatementSetupPage, meta: { permission: 'reports.manage' } },
  { path: '/statement-setup/:id(\\d+)', component: StatementEditorPage, meta: { permission: 'reports.manage' } },
  { path: '/trial-balance', component: TrialBalancePage, meta: { menu: 'Trial balance', group: 'Finance', icon: Scale, permission: 'ledger.view' } },
  { path: '/ledger', component: LedgerPage, meta: { menu: 'Ledger', group: 'Finance', icon: BookOpen, permission: 'ledger.view' } },
  { path: '/customers', component: SubAccountsPage, props: { type: 'customer' }, meta: { menu: 'Customers', group: 'Finance', icon: Store, permission: 'accounts.view' } },
  { path: '/suppliers', component: SubAccountsPage, props: { type: 'supplier' }, meta: { menu: 'Suppliers', group: 'Finance', icon: Truck, permission: 'accounts.view' } },
  { path: '/bank-accounts', component: SubAccountsPage, props: { type: 'bank' }, meta: { menu: 'Bank accounts', group: 'Finance', icon: Landmark, permission: 'accounts.view' } },
  { path: '/accounts', component: AccountsPage, meta: { menu: 'Accounts', group: 'Finance', icon: ListTree, permission: 'accounts.view' } },
  { path: '/categories', component: CategoriesPage, meta: { menu: 'Categories', group: 'Finance', icon: ChartNoAxesGantt, permission: 'accounts.view' } },
  { path: '/dimensions', component: DimensionsPage, meta: { menu: 'Dimensions', group: 'Finance', icon: Layers, permission: 'accounts.view' } },
  { path: '/periods', component: PeriodsPage, meta: { menu: 'Periods', group: 'Finance', icon: CalendarDays, permission: 'periods.view' } },
  { path: '/finance-setup', component: FinanceSetupPage, meta: { menu: 'Finance setup', group: 'Finance', icon: Settings, permission: 'accounts.view' } },
  { path: '/tax', component: TaxPage, meta: { permission: 'accounts.view' } },
  { path: '/account-rules', component: AccountRulesPage, meta: { permission: 'accounts.view' } },
  { path: '/companies', component: CompaniesPage, meta: { menu: 'Companies', group: 'Set-up', icon: Building2, permission: 'companies.manage' } },
  { path: '/users', component: UsersPage, meta: { menu: 'Users', group: 'Set-up', icon: Users, permission: 'users.manage' } },
  { path: '/roles', component: RolesPage, meta: { menu: 'Roles', group: 'Set-up', icon: ShieldCheck, permission: 'roles.manage' } },
  { path: '/approval-setup', component: ApprovalSetupPage, meta: { menu: 'Approval setup', group: 'Set-up', icon: Stamp, permission: 'approvals.manage' } },
  { path: '/activity', component: ActivityPage, meta: { menu: 'Activity', group: 'Set-up', icon: History, permission: 'activity.view' } },
  { path: '/sign-in', component: SignInPage, meta: { open: true, bare: true, full: true } },
  { path: '/set-up', component: SetUpPage, meta: { open: true, bare: true } },
  { path: '/status', component: StatusPage, meta: { open: true } },
  { path: '/:address(.*)*', component: NotFoundPage, meta: { open: true } },
]

export const router = createRouter({ history: createWebHistory(), routes })

router.beforeEach(async (to) => {
  if (to.meta.open) return true
  const session = useSession()
  if (!session.me) {
    try {
      await session.load()
    } catch {
      return '/status'
    }
  }
  if (!session.me) return { path: '/sign-in', query: to.path === '/' ? {} : { next: to.fullPath } }
  if (to.meta.permission && !session.canIn(to.meta.permission)) return '/'
  return true
})

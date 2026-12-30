import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import AccountsPage from './pages/AccountsPage.vue'
import ActivityPage from './pages/ActivityPage.vue'
import CategoriesPage from './pages/CategoriesPage.vue'
import CompaniesPage from './pages/CompaniesPage.vue'
import DimensionsPage from './pages/DimensionsPage.vue'
import HomePage from './pages/HomePage.vue'
import NotFoundPage from './pages/NotFoundPage.vue'
import PeriodsPage from './pages/PeriodsPage.vue'
import RolesPage from './pages/RolesPage.vue'
import SetUpPage from './pages/SetUpPage.vue'
import SignInPage from './pages/SignInPage.vue'
import StatusPage from './pages/StatusPage.vue'
import UsersPage from './pages/UsersPage.vue'
import { useSession } from './stores/session'

declare module 'vue-router' {
  interface RouteMeta {
    /** Works without signing in. */
    open?: boolean
    /** Leave the page out without this permission in at least one company. */
    permission?: string
    /** The name in the menu. */
    menu?: string
  }
}

export const routes: RouteRecordRaw[] = [
  { path: '/', component: HomePage, meta: { menu: 'Home' } },
  { path: '/accounts', component: AccountsPage, meta: { menu: 'Accounts', permission: 'accounts.view' } },
  { path: '/categories', component: CategoriesPage, meta: { menu: 'Categories', permission: 'accounts.view' } },
  { path: '/dimensions', component: DimensionsPage, meta: { menu: 'Dimensions', permission: 'accounts.view' } },
  { path: '/periods', component: PeriodsPage, meta: { menu: 'Periods', permission: 'periods.view' } },
  { path: '/companies', component: CompaniesPage, meta: { menu: 'Companies', permission: 'companies.manage' } },
  { path: '/users', component: UsersPage, meta: { menu: 'Users', permission: 'users.manage' } },
  { path: '/roles', component: RolesPage, meta: { menu: 'Roles', permission: 'roles.manage' } },
  { path: '/activity', component: ActivityPage, meta: { menu: 'Activity', permission: 'activity.view' } },
  { path: '/sign-in', component: SignInPage, meta: { open: true } },
  { path: '/set-up', component: SetUpPage, meta: { open: true } },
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

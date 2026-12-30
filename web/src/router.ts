import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import ActivityPage from './pages/ActivityPage.vue'
import CompaniesPage from './pages/CompaniesPage.vue'
import HomePage from './pages/HomePage.vue'
import NotFoundPage from './pages/NotFoundPage.vue'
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
    /** Leave the page out without this permission. */
    permission?: string
    /** The name in the menu. */
    menu?: string
  }
}

export const routes: RouteRecordRaw[] = [
  { path: '/', component: HomePage, meta: { menu: 'Home' } },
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
  if (to.meta.permission && !session.can(to.meta.permission)) return '/'
  return true
})

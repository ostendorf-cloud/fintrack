import {
  createRouter,
  createWebHistory,
  type RouteRecordRaw,
  type Router,
  type RouterHistory,
} from 'vue-router'

import './meta'
import { createAuthGuard } from './guard'
import { withLocale } from './locale'
import { accountRoutes } from './routes/accounts'
import { connectionRoutes } from './routes/connections'
import { dashboardRoutes } from './routes/dashboard'
import { loginRoutes } from './routes/login'
import { projectRoutes } from './routes/projects'
import { taxRoutes } from './routes/tax'
import { transactionRoutes } from './routes/transactions'
import type { Session } from '../session'

// One module per feature under ./routes, keyed by its file name, so each feature issue
// edits only its own file. A test fails when a file under ./routes is missing here.
export const routeModules: Record<string, RouteRecordRaw[]> = {
  login: loginRoutes,
  dashboard: dashboardRoutes,
  accounts: accountRoutes,
  transactions: transactionRoutes,
  projects: projectRoutes,
  tax: taxRoutes,
  connections: connectionRoutes,
}

// The feature routes, written without a language prefix. withLocale puts them under /de
// and /en and adds the redirect and the 404 view.
export const routes: RouteRecordRaw[] = Object.values(routeModules).flat()

export function createAppRouter(
  session: Session,
  history: RouterHistory = createWebHistory(),
): Router {
  const router: Router = createRouter({
    history,
    routes: withLocale(routes, () => router),
  })
  router.beforeEach(createAuthGuard(session))
  return router
}

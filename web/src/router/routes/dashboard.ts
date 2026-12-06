import type { RouteRecordRaw } from 'vue-router'

export const dashboardRoutes: RouteRecordRaw[] = [
  {
    path: '/',
    name: 'dashboard',
    component: () => import('../../views/DashboardView.vue'),
    meta: { nav: { labelKey: 'dashboard.nav', order: 10 } },
  },
]

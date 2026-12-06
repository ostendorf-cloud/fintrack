import type { RouteRecordRaw } from 'vue-router'

export const accountRoutes: RouteRecordRaw[] = [
  {
    path: '/accounts',
    name: 'accounts',
    component: () => import('../../views/AccountsView.vue'),
    meta: { nav: { labelKey: 'accounts.nav', order: 20 } },
  },
]

import type { RouteRecordRaw } from 'vue-router'

export const transactionRoutes: RouteRecordRaw[] = [
  {
    path: '/transactions',
    name: 'transactions',
    component: () => import('../../views/TransactionsView.vue'),
    meta: { nav: { labelKey: 'transactions.nav', order: 30 } },
  },
]

import type { RouteRecordRaw } from 'vue-router'

export const taxRoutes: RouteRecordRaw[] = [
  {
    path: '/tax',
    name: 'tax',
    component: () => import('../../views/TaxView.vue'),
    meta: { nav: { labelKey: 'tax.nav', order: 50 } },
  },
]

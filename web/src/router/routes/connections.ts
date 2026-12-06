import type { RouteRecordRaw } from 'vue-router'

export const connectionRoutes: RouteRecordRaw[] = [
  {
    path: '/connections',
    name: 'connections',
    component: () => import('../../views/ConnectionsView.vue'),
    meta: { nav: { labelKey: 'connections.nav', order: 60 } },
  },
]

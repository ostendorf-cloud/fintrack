import type { RouteRecordRaw } from 'vue-router'

export const projectRoutes: RouteRecordRaw[] = [
  {
    path: '/projects',
    name: 'projects',
    component: () => import('../../views/ProjectsView.vue'),
    meta: { nav: { labelKey: 'projects.nav', order: 40 } },
  },
  {
    path: '/projects/:id',
    name: 'project',
    component: () => import('../../views/ProjectDetailView.vue'),
  },
]

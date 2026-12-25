// SPDX-License-Identifier: Elastic-2.0

// Says when a new version is there. Nuxt would reload at the next change of the address, also at one
// that a search field makes while somebody types.
export default defineNuxtPlugin({
  name: 'fintrack-update',
  setup(nuxtApp) {
    const ready = useState('update-ready', () => false)
    const router = useRouter()
    const base = useRuntimeConfig().app.baseURL
    const failed = new Set<unknown>()
    router.beforeEach(() => failed.clear())
    nuxtApp.hook('app:chunkError', ({ error }) => {
      failed.add(error)
    })
    // A page of the old version is gone from the server. The person leaves the page they are on anyway.
    router.onError((error, to) => {
      if (failed.has(error)) reloadNuxtApp({ path: base + to.fullPath.replace(/^\//, '') })
    })
    nuxtApp.hook('app:manifest:update', () => {
      ready.value = true
    })
  },
})

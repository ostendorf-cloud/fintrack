import { createGovueI18n, useTheme } from '@ostendorf-cloud/govue'
import { createApp } from 'vue'

import App from './App.vue'
import { createFintrackApi } from './api/client'
import { apiKey } from './api/key'
import { createAppI18n } from './i18n'
import { createAppRouter } from './router'
import { followUrlLocale, initialLocale } from './router/locale'
import { createSession, sessionKey } from './session'
import './styles.css'

// The theme never varies: this app ships one brand (src/theme/fintrack.css). The colour
// mode starts at "system" and the theme switch of govue changes it.
useTheme({ theme: 'fintrack' })

const i18n = createAppI18n(initialLocale(location.pathname))

// A 401 on any later request means the server ended the session. The client calls this
// once, and the operator lands on the login.
const api = createFintrackApi({
  onUnauthenticated: () => {
    session.clear()
    void router.push({ name: 'login', query: { redirect: router.currentRoute.value.fullPath } })
  },
})
const session = createSession(api)
const router = createAppRouter(session)

// govue's own components render their texts through govue's language layer. Sharing the
// app's vue-i18n instance makes them follow the app's language.
const govueI18n = createGovueI18n({ i18n })
followUrlLocale(router, govueI18n.language)

const app = createApp(App)
app.provide(sessionKey, session)
app.provide(apiKey, api)
app.use(router)
app.use(i18n)
app.use(govueI18n)
app.mount('#app')

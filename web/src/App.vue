<script setup lang="ts">
// App is the layout. A signed in route gets the header with the navigation, the signed in
// operator and the sign out button. A public route, the login and the 404, renders bare.
// The footer shows on every route.
import {
  GovueButton,
  GovueFooter,
  GovueHeader,
  GovueSkipLink,
  GovueToastHost,
} from '@ostendorf-cloud/govue'
import { computed, inject, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'

import AppNav from './components/AppNav.vue'
import { homeLocation, routeLocale } from './router/locale'
import { sessionKey } from './session'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = inject(sessionKey)

const loggingOut = ref(false)
const logoutError = ref('')

const bare = computed(() => route.meta.public === true)

async function logout(): Promise<void> {
  loggingOut.value = true
  logoutError.value = ''
  try {
    await session?.signOut()
    await router.push({ name: 'login', params: { locale: routeLocale(route) } })
  } catch {
    logoutError.value = t('common.logoutError')
  } finally {
    loggingOut.value = false
  }
}
</script>

<template>
  <GovueSkipLink>{{ t('common.skipToContent') }}</GovueSkipLink>

  <GovueHeader v-if="!bare">
    <template #brand>
      <RouterLink :to="homeLocation(route)" class="text-text">{{ t('common.appName') }}</RouterLink>
    </template>

    <AppNav />

    <template #actions>
      <span v-if="session?.me.value" class="hidden text-sm text-text-muted lg:inline">
        {{ t('common.signedInAs', { email: session.me.value.email }) }}
      </span>
      <GovueButton
        variant="secondary"
        :loading="loggingOut"
        :loading-label="t('common.loggingOut')"
        @click="logout"
      >
        {{ t('common.logout') }}
      </GovueButton>
    </template>
  </GovueHeader>

  <p v-if="logoutError" role="alert" class="px-4 py-2 text-danger-text sm:px-6">
    {{ logoutError }}
  </p>

  <RouterView />

  <!-- The imprint and the privacy notice live on the landing site. govue builds the links
       and the frontend server redirects them there. The app sells nothing, so no terms. -->
  <GovueFooter :legal="['imprint', 'privacy']" />

  <GovueToastHost />
</template>

<script setup lang="ts">
// LoginView signs the operator in with email and password. The server sets the session
// cookie. The view then loads /me, which hands out the CSRF token, and goes back to the
// page the guard interrupted. There is no registration link: the operator is created on
// the server.
import { GovueButton, GovueCard, GovueField, GovueInput, GovuePage } from '@ostendorf-cloud/govue'
import { isApiError } from '@ostendorf-cloud/govue'
import { computed, inject, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'

import { safeRedirect } from '../redirect'
import { routeLocale } from '../router/locale'
import { sessionKey } from '../session'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = inject(sessionKey)

const email = ref('')
const password = ref('')
const touched = ref(false)
const submitting = ref(false)
const failure = ref('')

const emailError = computed(() =>
  touched.value && email.value.trim() === '' ? t('login.validation.email') : undefined,
)
const passwordError = computed(() =>
  touched.value && password.value === '' ? t('login.validation.password') : undefined,
)

function message(error: unknown): string {
  if (isApiError(error) && error.isUnauthenticated) {
    return t('login.errors.unauthenticated')
  }
  if (isApiError(error) && error.isTransport) {
    return t('login.errors.network')
  }
  return t('login.errors.generic')
}

async function submit(): Promise<void> {
  touched.value = true
  failure.value = ''
  if (!session || email.value.trim() === '' || password.value === '') {
    return
  }
  submitting.value = true
  try {
    await session.signIn(email.value.trim(), password.value)
    const target = safeRedirect(route.query.redirect)
    await router.push(target ?? { name: 'dashboard', params: { locale: routeLocale(route) } })
  } catch (error) {
    failure.value = message(error)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <GovuePage :title="t('login.title')" :lead="t('login.lead')">
    <GovueCard>
      <form class="flex flex-col gap-4" novalidate @submit.prevent="submit">
        <GovueField :label="t('login.email')" :error="emailError" required>
          <GovueInput v-model="email" type="email" autocomplete="username" />
        </GovueField>
        <GovueField :label="t('login.password')" :error="passwordError" required>
          <GovueInput v-model="password" type="password" autocomplete="current-password" />
        </GovueField>
        <p v-if="failure" role="alert" class="text-danger-text">{{ failure }}</p>
        <GovueButton
          type="submit"
          variant="primary"
          :loading="submitting"
          :loading-label="t('login.submitting')"
        >
          {{ t('login.submit') }}
        </GovueButton>
      </form>
    </GovueCard>
  </GovuePage>
</template>

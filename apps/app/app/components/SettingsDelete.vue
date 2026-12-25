<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
const notify = useNotify()
const { deleteMe } = useMutations()
const confirm = ref(false)

async function remove() {
  try {
    await deleteMe.mutateAsync()
    session.clear()
    await navigateTo(localePath('/sign-in'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('settings.delete.title') }}</h2>
      <UiCardDescription>{{ t('settings.delete.text') }}</UiCardDescription>
    </UiCardHeader>
    <UiCardContent>
      <UiButton
        variant="destructive"
        class="max-md:h-11"
        :disabled="deleteMe.isLoading.value"
        @click="confirm = true"
      >
        {{ t('settings.delete.action') }}
      </UiButton>
      <ConfirmDialog
        v-model:open="confirm"
        :title="t('settings.delete.confirmTitle')"
        :description="t('settings.delete.confirmText', { email: session.me?.email ?? '' })"
        :confirm-label="t('settings.delete.action')"
        @confirm="remove"
      />
    </UiCardContent>
  </UiCard>
</template>

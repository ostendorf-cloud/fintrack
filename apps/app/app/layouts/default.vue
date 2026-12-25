<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Language } from '@fintrack/api-client'

const { t, locale } = useI18n()
const { $api } = useNuxtApp()
const session = useSessionStore()
const base = useRuntimeConfig().app.baseURL

// A subscription of somebody else on this device is removed, and the own one follows the language.
watch(
  [() => session.me?.id, locale],
  ([user, language]) => {
    if (user) void reconcileSubscription($api, base, user, language as Language)
  },
  { immediate: true },
)

useFocusMainHeading()
useLiveEvents()
</script>

<template>
  <UiSidebarProvider>
    <SkipLink />
    <AppSidebar />
    <UiSidebarInset id="main" tabindex="-1" class="min-w-0 outline-none">
      <header class="flex h-14 items-center gap-2 border-b px-4 md:hidden">
        <CustomSidebarTrigger :label="t('nav.toggle')" />
        <span class="font-semibold">{{ t('app.name') }}</span>
      </header>
      <div class="w-full max-w-5xl flex-1 p-4 md:p-8">
        <ConsentBanner />
        <slot />
      </div>
    </UiSidebarInset>
    <UiToaster />
    <UpdateNotice />
  </UiSidebarProvider>
</template>

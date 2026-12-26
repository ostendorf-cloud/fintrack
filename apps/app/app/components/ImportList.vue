<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Import } from '@cashflut/api-client'

// The imported files of an account, newest first. Each can be taken back.
const props = defineProps<{ accountId: string }>()
const { t } = useI18n()
const { day, dateTime } = useFormat()
const notify = useNotify()
const { undoImport } = useMutations()

const query = useImportsQuery(() => props.accountId, true)
const items = computed(() => query.data.value?.items ?? [])
const status = computed(() => pickViewStatus(query.status.value, items.value.length))

const target = ref<Import | null>(null)
const undoOpen = ref(false)

function ask(item: Import) {
  target.value = item
  undoOpen.value = true
}

async function undo() {
  if (!target.value) return
  try {
    await undoImport.mutateAsync({ id: props.accountId, importId: target.value.id })
    notify.success(t('account.imports.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <section aria-labelledby="account-imports" class="flex flex-col gap-3">
    <h2 id="account-imports" class="font-semibold">{{ t('account.imports.title') }}</h2>
    <div v-if="status === 'loading'" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-16" />
    </div>
    <UiAlert v-else-if="status === 'error'" variant="destructive" role="alert">
      <UiAlertDescription>
        <p>{{ t('account.imports.failed') }}</p>
        <UiButton variant="outline" size="sm" class="mt-3" @click="query.refetch()">
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <p v-else-if="status === 'empty'" class="text-sm text-muted-foreground">
      {{ t('account.imports.empty') }}
    </p>
    <ul v-else class="divide-y overflow-hidden rounded-lg border bg-card">
      <li v-for="item in items" :key="item.id" class="flex flex-wrap items-center justify-between gap-3 p-4">
        <div class="flex min-w-0 flex-col gap-0.5">
          <p class="font-medium">{{ dateTime(item.created_at) }}</p>
          <p class="text-sm text-muted-foreground">
            {{ t(`importFormat.${item.format}`) }} · {{ t('account.imports.rows', item.inserted) }}
          </p>
          <p v-if="item.first_date && item.last_date" class="text-sm text-muted-foreground">
            {{ t('account.imports.period', { from: day(item.first_date), to: day(item.last_date) }) }}
          </p>
        </div>
        <UiButton
          variant="outline"
          class="max-md:h-11"
          :aria-label="t('account.imports.undoName', { date: dateTime(item.created_at) })"
          :disabled="undoImport.isLoading.value"
          @click="ask(item)"
        >
          {{ t('account.imports.undo') }}
        </UiButton>
      </li>
    </ul>
    <ConfirmDialog
      v-model:open="undoOpen"
      :title="t('account.imports.confirmTitle', { date: target ? dateTime(target.created_at) : '' })"
      :description="t('account.imports.confirmText', target?.inserted ?? 0)"
      :confirm-label="t('account.imports.undo')"
      @confirm="undo"
    />
  </section>
</template>

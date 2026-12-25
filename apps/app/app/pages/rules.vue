<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { CategoryRule } from '@cashflut/api-client'

const { t } = useI18n()
const notify = useNotify()
const { decimal } = useFormat()
const { name } = useCategories()
const { spaceId, options: spaces } = useSpaceChoice()
const { deleteRule } = useMutations()
useHead({ title: () => t('rules.title') })

const query = useRulesQuery()
const rules = computed(() =>
  (query.data.value?.items ?? []).filter((rule) => rule.space_id === spaceId.value),
)
const status = computed(() => pickViewStatus(query.status.value, rules.value.length))

/** The conditions of a rule as sentences. All of them must hold. */
function conditions(rule: CategoryRule): string[] {
  const out: string[] = []
  if (rule.counterparty) out.push(t('rules.condition.counterparty', { value: rule.counterparty }))
  if (rule.counterparty_iban) out.push(t('rules.condition.iban', { value: rule.counterparty_iban }))
  if (rule.purpose) out.push(t('rules.condition.purpose', { value: rule.purpose }))
  if (rule.amount_min) out.push(t('rules.condition.amountMin', { value: decimal(rule.amount_min) }))
  if (rule.amount_max) out.push(t('rules.condition.amountMax', { value: decimal(rule.amount_max) }))
  if (rule.merchant_category_code) {
    out.push(t('rules.condition.code', { value: rule.merchant_category_code }))
  }
  return out
}

const editOpen = ref(false)
const editing = ref<CategoryRule | null>(null)
function edit(rule: CategoryRule | null) {
  editing.value = rule
  editOpen.value = true
}

const deleteOpen = ref(false)
const deleting = ref<CategoryRule | null>(null)
function askDelete(rule: CategoryRule) {
  deleting.value = rule
  deleteOpen.value = true
}
async function remove() {
  if (!deleting.value) return
  try {
    await deleteRule.mutateAsync(deleting.value.id)
    notify.success(t('rules.delete.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="t('rules.title')"
    :description="t('rules.description')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('rules.empty.title')"
    :empty-text="t('rules.empty.text')"
    @retry="query.refetch()"
  >
    <template #actions>
      <UiButton v-if="status === 'content'" class="max-md:h-11" @click="edit(null)">
        {{ t('rule.create') }}
      </UiButton>
    </template>
    <template v-if="spaces.length > 1" #filters>
      <SelectField v-model="spaceId" class="max-w-xs" :label="t('categories.space')" :options="spaces" />
    </template>
    <template #empty-action>
      <UiButton class="max-md:h-11" @click="edit(null)">{{ t('rule.create') }}</UiButton>
    </template>

    <ol class="divide-y rounded-lg border bg-card">
      <li v-for="rule in rules" :key="rule.id" class="flex flex-wrap items-start justify-between gap-3 p-4">
        <div class="flex min-w-0 flex-col gap-1">
          <h2 class="font-semibold break-words">{{ name(rule.category_id) }}</h2>
          <ul class="text-sm break-words">
            <li v-for="condition in conditions(rule)" :key="condition">{{ condition }}</li>
          </ul>
          <p class="text-sm text-muted-foreground">{{ t('rules.priority', { value: rule.priority }) }}</p>
        </div>
        <div class="flex gap-2">
          <UiButton variant="outline" size="sm" class="max-md:h-11" @click="edit(rule)">
            {{ t('rules.edit') }}
            <span class="sr-only">{{ name(rule.category_id) }}</span>
          </UiButton>
          <UiButton variant="outline" size="sm" class="max-md:h-11" @click="askDelete(rule)">
            {{ t('rules.delete.action') }}
            <span class="sr-only">{{ name(rule.category_id) }}</span>
          </UiButton>
        </div>
      </li>
    </ol>

    <template #dialogs>
      <RuleDialog v-model:open="editOpen" :space-id="spaceId" :rule="editing" />
      <ConfirmDialog
        v-model:open="deleteOpen"
        :title="t('rules.delete.title', { name: deleting ? name(deleting.category_id) : '' })"
        :description="t('rules.delete.text')"
        :confirm-label="t('rules.delete.action')"
        @confirm="remove"
      />
    </template>
  </ViewFrame>
</template>

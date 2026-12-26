<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { periods } from '~/utils/budget'

const { t } = useI18n()
const notify = useNotify()
const { spaceId, options: spaces } = useSpaceChoice()
const { name } = useCategories()
const query = useBudgetsQuery()
const { deleteBudget } = useMutations()
useHead({ title: () => t('budgets.title') })

type Budget = Schemas['Budget']

const shown = computed(() =>
  (query.data.value?.items ?? []).filter((item) => item.space_id === spaceId.value),
)
const sections = computed(() =>
  periods
    .map((period) => ({ period, items: shown.value.filter((item) => item.period === period) }))
    .filter((section) => section.items.length > 0),
)
const status = computed(() => pickViewStatus(query.status.value, shown.value.length))

const dialogOpen = ref(false)
const editing = ref<Budget | null>(null)

function start(budget: Budget | null) {
  editing.value = budget
  dialogOpen.value = true
}

const deleteOpen = ref(false)
const deleting = ref<Budget | null>(null)

function startDelete(budget: Budget) {
  deleting.value = budget
  deleteOpen.value = true
}

async function remove() {
  if (!deleting.value) return
  try {
    await deleteBudget.mutateAsync(deleting.value.id)
    notify.success(t('budgets.delete.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="t('budgets.title')"
    :description="t('budgets.description')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('budgets.empty.title')"
    :empty-text="t('budgets.empty.text')"
    @retry="query.refetch()"
  >
    <template #actions>
      <UiButton class="max-md:h-11" @click="start(null)">{{ t('budgets.create') }}</UiButton>
    </template>
    <template v-if="spaces.length > 1" #filters>
      <SelectField v-model="spaceId" class="max-w-xs" :label="t('budgets.space')" :options="spaces" />
    </template>
    <template #empty-action>
      <UiButton class="max-md:h-11" @click="start(null)">{{ t('budgets.create') }}</UiButton>
    </template>

    <section
      v-for="section in sections"
      :key="section.period"
      class="flex min-w-0 flex-col gap-3"
      :aria-labelledby="`budgets-${section.period}`"
    >
      <h2 :id="`budgets-${section.period}`" class="font-semibold">
        {{ t(`budgets.section.${section.period}`) }}
      </h2>
      <ul class="divide-y rounded-lg border bg-card">
        <BudgetItem
          v-for="budget in section.items"
          :key="budget.id"
          :budget="budget"
          @change="start(budget)"
          @remove="startDelete(budget)"
        />
      </ul>
    </section>

    <template #dialogs>
      <BudgetDialog v-model:open="dialogOpen" :space-id="spaceId" :budget="editing" />
      <ConfirmDialog
        v-model:open="deleteOpen"
        :title="t('budgets.delete.title', { name: deleting ? name(deleting.category_id) : '' })"
        :description="t('budgets.delete.text')"
        :confirm-label="t('budgets.delete.confirm')"
        @confirm="remove"
      />
    </template>
  </ViewFrame>
</template>

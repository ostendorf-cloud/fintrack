<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { goalCurrencies } from '~/utils/goal'

const { t } = useI18n()
const notify = useNotify()
const localePath = useLocalePath()
const session = useSessionStore()
const { money } = useFormat()
const { spaceId, options: spaces } = useSpaceChoice()
const query = useGoalsQuery()
const { deleteGoal } = useMutations()
useHead({ title: () => t('goals.title') })

type Goal = Schemas['Goal']

const shown = computed(() =>
  (query.data.value?.items ?? []).filter((item) => item.space_id === spaceId.value),
)
const status = computed(() => pickViewStatus(query.status.value, shown.value.length))

// The verdict comes from the forecast of the view that belongs to the space.
const household = computed(() => spaceId.value === session.household?.id)
const view = computed(() => (household.value ? 'household' : 'person'))
const forecast = useForecastQuery(view)
const verdicts = computed(() => {
  if (!forecast.data.value) return []
  return goalCurrencies(shown.value).map((currency) => {
    const found = forecast.data.value?.currencies.find((item) => item.currency === currency)
    const link = { path: localePath('/forecast'), query: { view: view.value, currency } }
    if (!found?.goals_per_month || found.left_per_month === null) {
      return { currency, link, text: t('goals.verdict.noForecast', { currency }) }
    }
    const values = {
      need: money(found.goals_per_month, currency),
      left: money(found.left_per_month, currency),
    }
    const need = household.value ? t('goals.verdict.needHousehold', values) : t('goals.verdict.need', values)
    const verdict = found.goals_state === 'enough' ? t('goals.verdict.enough') : t('goals.verdict.short')
    return { currency, link, text: `${need} ${t('goals.verdict.expected', values)} ${verdict}` }
  })
})

const dialogOpen = ref(false)
const editing = ref<Goal | null>(null)

function start(goal: Goal | null) {
  editing.value = goal
  dialogOpen.value = true
}

const deleteOpen = ref(false)
const deleting = ref<Goal | null>(null)

function startDelete(goal: Goal) {
  deleting.value = goal
  deleteOpen.value = true
}

async function remove() {
  if (!deleting.value) return
  try {
    await deleteGoal.mutateAsync(deleting.value.id)
    notify.success(t('goals.delete.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="t('goals.title')"
    :description="t('goals.description')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('goals.empty.title')"
    :empty-text="t('goals.empty.text')"
    @retry="query.refetch()"
  >
    <template #actions>
      <UiButton class="max-md:h-11" @click="start(null)">{{ t('goals.create') }}</UiButton>
    </template>
    <template v-if="spaces.length > 1" #filters>
      <SelectField v-model="spaceId" class="max-w-xs" :label="t('goals.space')" :options="spaces" />
    </template>
    <template #empty-action>
      <UiButton class="max-md:h-11" @click="start(null)">{{ t('goals.create') }}</UiButton>
    </template>

    <ul v-if="verdicts.length > 0" class="flex flex-col gap-2">
      <li v-for="item in verdicts" :key="item.currency" class="rounded-lg border p-4">
        <p>{{ item.text }}</p>
        <NuxtLink :to="item.link" class="inline-flex min-h-6 items-center underline max-md:min-h-11">
          {{ t('goals.verdict.open') }}
          <span class="sr-only">{{ item.currency }}</span>
        </NuxtLink>
      </li>
    </ul>
    <ul class="divide-y rounded-lg border bg-card">
      <GoalItem
        v-for="goal in shown"
        :key="goal.id"
        :goal="goal"
        @change="start(goal)"
        @remove="startDelete(goal)"
      />
    </ul>

    <template #dialogs>
      <GoalDialog v-model:open="dialogOpen" :space-id="spaceId" :goal="editing" />
      <ConfirmDialog
        v-model:open="deleteOpen"
        :title="t('goals.delete.title', { name: deleting?.name ?? '' })"
        :description="t('goals.delete.text')"
        :confirm-label="t('goals.delete.confirm')"
        @confirm="remove"
      />
    </template>
  </ViewFrame>
</template>

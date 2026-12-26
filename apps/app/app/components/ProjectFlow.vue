<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Transaction } from '@cashflut/api-client'
import { projectChoices, projectOfSpace } from '~/utils/project'

// The projects of one transaction: one of the personal space, and one of the household for a
// transaction of a household account. The page keeps it outside its list.
const transaction = defineModel<Transaction | null>('transaction', { required: true })
const { t } = useI18n()
const notify = useNotify()
const session = useSessionStore()
const { day, signedMoney } = useFormat()
const query = useProjectsQuery()
const { addProjectTransaction, removeProjectTransaction } = useMutations()

const projects = computed(() => query.data.value?.items ?? [])
const open = ref(false)
const failure = ref<unknown>(null)
/** The project per space as it is stored, and as it is chosen. */
const stored = ref<Record<string, string>>({})
const choice = ref<Record<string, string>>({})

const spaces = computed(() => {
  const value = transaction.value
  if (!value) return []
  const personal = session.me?.personal_space_id ?? ''
  const household = session.household
  return [
    { id: personal, label: t('projects.flow.personal') },
    ...(household && value.space_id === household.id
      ? [{ id: household.id, label: t('projects.flow.household', { name: household.name }) }]
      : []),
  ]
})

watch(transaction, (value) => {
  if (!value) return
  stored.value = Object.fromEntries(
    spaces.value.map((space) => [space.id, projectOfSpace(projects.value, value.project_ids, space.id)]),
  )
  choice.value = { ...stored.value }
  failure.value = null
  open.value = true
})
watch(open, (value) => {
  if (!value) transaction.value = null
})

const fields = computed(() =>
  spaces.value.map((space) => {
    const current = stored.value[space.id] ?? ''
    const choices = projectChoices(projects.value, space.id, current)
    const locked = choices.some((project) => project.id === current && project.closed_at !== null)
    return {
      ...space,
      locked,
      options: [
        { value: '', label: t('projects.flow.none') },
        ...choices.map((project) => ({ value: project.id, label: project.name })),
      ],
    }
  }),
)

const description = computed(() => {
  const value = transaction.value
  if (!value) return ''
  const name = value.counterparty_name || t('transactions.noCounterparty')
  return `${name}, ${day(value.booking_date)}, ${signedMoney(value.amount, value.currency)}`
})

async function save() {
  const value = transaction.value
  if (!value) return
  failure.value = null
  try {
    for (const space of spaces.value) {
      const chosen = choice.value[space.id] ?? ''
      const current = stored.value[space.id] ?? ''
      if (chosen === current) continue
      if (chosen) await addProjectTransaction.mutateAsync({ id: chosen, transactionId: value.id })
      else await removeProjectTransaction.mutateAsync({ id: current, transactionId: value.id })
      // Stored now, so a second try after a failure does not send it again.
      stored.value = { ...stored.value, [space.id]: chosen }
    }
    open.value = false
    notify.success(t('projects.flow.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('projects.flow.title')"
    :description="description"
    :submit-label="t('form.save')"
    :busy="addProjectTransaction.isLoading.value || removeProjectTransaction.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <SelectField
      v-for="field in fields"
      :key="field.id"
      v-model="choice[field.id]!"
      :label="field.label"
      :options="field.options"
      :disabled="field.locked"
      :hint="field.locked ? t('projects.flow.locked') : undefined"
    />
  </FormDialog>
</template>

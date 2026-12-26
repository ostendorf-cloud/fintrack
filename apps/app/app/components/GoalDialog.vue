<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { emptyGoal, goalAccounts, goalForm, goalInput, type GoalErrors } from '~/utils/goal'

// Adds a goal to one space, or changes one. The space and the currency of a goal stay.
const props = defineProps<{ spaceId: string; goal: Schemas['Goal'] | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const notify = useNotify()
const session = useSessionStore()
const accounts = useAccountsQuery()
const { createGoal, updateGoal } = useMutations()

const form = ref(emptyGoal())
const errors = ref<GoalErrors>({})
const failure = ref<unknown>(null)

watch(open, (value) => {
  if (!value) return
  form.value = props.goal ? goalForm(locale.value, props.goal) : emptyGoal()
  errors.value = {}
  failure.value = null
})

const sources = computed(() => [
  { value: 'account', label: t('goals.source.account') },
  { value: 'manual', label: t('goals.source.manual') },
])
const accountOptions = computed(() => [
  { value: '', label: t('goals.dialog.chooseAccount') },
  ...goalAccounts(
    accounts.data.value?.items ?? [],
    props.spaceId,
    props.spaceId === session.household?.id,
    form.value.currency,
  ).map((account) => ({ value: account.id, label: account.name })),
])

async function save() {
  // An account that the currency ruled out is no choice any more.
  if (!accountOptions.value.some((option) => option.value === form.value.account_id)) {
    form.value.account_id = ''
  }
  const result = goalInput(locale.value, form.value)
  errors.value = result.errors
  failure.value = null
  if (!result.input) return
  const { currency, ...values } = result.input
  try {
    if (props.goal) await updateGoal.mutateAsync({ id: props.goal.id, goal: values })
    else await createGoal.mutateAsync({ ...values, currency, space_id: props.spaceId })
    open.value = false
    notify.success(t('goals.dialog.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="goal ? t('goals.dialog.editTitle', { name: goal.name }) : t('goals.create')"
    :description="t('goals.dialog.text')"
    :submit-label="goal ? t('form.save') : t('goals.create')"
    :busy="createGoal.isLoading.value || updateGoal.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <TextField
      v-model="form.name"
      :label="t('goals.field.name')"
      :error="errors.name"
      :maxlength="100"
      required
    />
    <TextField
      v-model="form.amount"
      inputmode="decimal"
      :label="t('goals.field.amount')"
      :error="errors.amount"
      :maxlength="30"
      required
    />
    <TextField
      v-if="!goal"
      v-model="form.currency"
      :label="t('goals.field.currency')"
      :hint="t('goals.field.currencyHint')"
      :error="errors.currency"
      :maxlength="3"
      required
    />
    <TextField
      v-model="form.due_on"
      type="date"
      :label="t('goals.field.dueOn')"
      :hint="t('goals.field.dueOnHint')"
    />
    <SelectField v-model="form.source" :label="t('goals.field.source')" :options="sources" />
    <SelectField
      v-if="form.source === 'account'"
      v-model="form.account_id"
      :label="t('goals.field.account')"
      :hint="t('goals.field.accountHint')"
      :options="accountOptions"
      :error="errors.account_id"
    />
    <TextField
      v-else
      v-model="form.saved"
      inputmode="decimal"
      :label="t('goals.field.saved')"
      :error="errors.saved"
      :maxlength="30"
      required
    />
  </FormDialog>
</template>

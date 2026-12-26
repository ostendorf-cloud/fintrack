<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { budgetForm, budgetInput, emptyBudget, periods, type BudgetErrors } from '~/utils/budget'

// Adds a budget of one space, or changes the limit and the carry over of one.
const props = defineProps<{ spaceId: string; budget: Schemas['Budget'] | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const notify = useNotify()
const { inSpace, label, path, items } = useCategories()
const { createBudget, updateBudget } = useMutations()

const form = ref(emptyBudget())
const errors = ref<BudgetErrors>({})
const failure = ref<unknown>(null)

watch(open, (value) => {
  if (!value) return
  form.value = props.budget ? budgetForm(locale.value, props.budget) : emptyBudget()
  errors.value = {}
  failure.value = null
})

const categories = computed(() => [
  { value: '', label: t('budgets.dialog.chooseCategory') },
  ...categoryOptions(
    inSpace(props.spaceId).filter((category) => category.kind === 'spending'),
    label,
  ),
])
const periodOptions = computed(() =>
  periods.map((period) => ({ value: period, label: t(`budgets.period.${period}`) })),
)
const title = computed(() => {
  if (!props.budget) return t('budgets.create')
  const category = items.value.find((item) => item.id === props.budget!.category_id)
  return t('budgets.dialog.editTitle', { name: category ? path(category) : '' })
})
const carryId = useId()

async function save() {
  const result = budgetInput(locale.value, form.value)
  errors.value = result.errors
  failure.value = null
  if (!result.input) return
  try {
    if (props.budget) {
      const { amount, carry_over } = result.input
      await updateBudget.mutateAsync({ id: props.budget.id, budget: { amount, carry_over } })
    } else await createBudget.mutateAsync(result.input)
    open.value = false
    notify.success(t('budgets.dialog.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="title"
    :description="budget ? t('budgets.dialog.editText') : t('budgets.dialog.createText')"
    :submit-label="budget ? t('form.save') : t('budgets.create')"
    :busy="createBudget.isLoading.value || updateBudget.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <template v-if="!budget">
      <SelectField
        v-model="form.category_id"
        :label="t('budgets.field.category')"
        :options="categories"
        :error="errors.category_id"
      />
      <SelectField v-model="form.period" :label="t('budgets.field.period')" :options="periodOptions" />
    </template>
    <TextField
      v-model="form.amount"
      inputmode="decimal"
      :label="t('budgets.field.amount')"
      :error="errors.amount"
      :maxlength="30"
      required
    />
    <TextField
      v-if="!budget"
      v-model="form.currency"
      :label="t('budgets.field.currency')"
      :hint="t('budgets.field.currencyHint')"
      :error="errors.currency"
      :maxlength="3"
      required
    />
    <UiField v-if="form.period === 'monthly'" orientation="horizontal">
      <UiCheckbox
        :id="carryId"
        :model-value="form.carry_over"
        :aria-describedby="`${carryId}-hint`"
        @update:model-value="form.carry_over = $event === true"
      />
      <UiFieldContent>
        <UiFieldLabel :for="carryId">{{ t('budgets.field.carryOver') }}</UiFieldLabel>
        <UiFieldDescription :id="`${carryId}-hint`">{{
          t('budgets.field.carryOverHint')
        }}</UiFieldDescription>
      </UiFieldContent>
    </UiField>
  </FormDialog>
</template>

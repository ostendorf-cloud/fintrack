<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Transaction } from '@fintrack/api-client'

// Correcting the category of one transaction, then the offer to make a rule of it. The page keeps
// it outside its list: a corrected row may leave a filtered list while the offer is open.
const transaction = defineModel<Transaction | null>('transaction', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { day, signedMoney } = useFormat()
const { options } = useCategories()
const { setCategory, resetCategory } = useMutations()

const chooseOpen = ref(false)
const offerOpen = ref(false)
const ruleOpen = ref(false)
const choice = ref('')
const failure = ref<unknown>(null)
// What the offer and the rule are about, after the dialog of the category closed.
const corrected = ref<Transaction | null>(null)

watch(transaction, (value) => {
  if (!value) return
  choice.value = value.category_id ?? ''
  failure.value = null
  chooseOpen.value = true
})
watch(chooseOpen, (open) => {
  if (!open) transaction.value = null
})

const choices = computed(() => [
  { value: '', label: t('category.unsorted') },
  ...options(transaction.value?.space_id ?? ''),
])
const origin = computed(() => {
  const source = transaction.value?.category_source
  return source ? t(`categorySource.${source}`) : t('category.notSorted')
})
const description = computed(() => {
  const value = transaction.value
  if (!value) return ''
  const name = value.counterparty_name || t('transactions.noCounterparty')
  return `${name}, ${day(value.booking_date)}, ${signedMoney(value.amount, value.currency)}`
})
const draft = computed(() =>
  corrected.value
    ? { ...draftRule(corrected.value), category_id: corrected.value.category_id ?? '' }
    : undefined,
)

async function save() {
  const value = transaction.value
  if (!value) return
  const categoryId = choice.value || null
  // Saving what is there already would turn an automatic value into one set by hand.
  if (categoryId === value.category_id) {
    chooseOpen.value = false
    return
  }
  failure.value = null
  try {
    corrected.value = await setCategory.mutateAsync({ id: value.id, categoryId })
    chooseOpen.value = false
    notify.success(t('category.saved'))
    // A rule needs a category.
    offerOpen.value = categoryId !== null
  } catch (error) {
    failure.value = error
  }
}

async function reset() {
  const value = transaction.value
  if (!value) return
  failure.value = null
  try {
    await resetCategory.mutateAsync(value.id)
    chooseOpen.value = false
    notify.success(t('category.reset.done'))
  } catch (error) {
    failure.value = error
  }
}

function makeRule() {
  offerOpen.value = false
  ruleOpen.value = true
}
</script>

<template>
  <FormDialog
    v-model:open="chooseOpen"
    :title="t('category.dialog.title')"
    :description="description"
    :submit-label="t('category.dialog.save')"
    :busy="setCategory.isLoading.value || resetCategory.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <SelectField v-model="choice" :label="t('category.dialog.field')" :options="choices" :hint="origin" />
    <div v-if="transaction?.category_source === 'manual'">
      <UiButton
        type="button"
        variant="outline"
        class="h-auto py-2 whitespace-normal max-md:min-h-11"
        :disabled="resetCategory.isLoading.value"
        @click="reset"
      >
        {{ t('category.reset.action') }}
      </UiButton>
    </div>
  </FormDialog>
  <FormDialog
    v-model:open="offerOpen"
    :title="t('category.offer.title')"
    :description="t('category.offer.text')"
    :submit-label="t('rule.create')"
    @submit="makeRule"
  />
  <RuleDialog v-model:open="ruleOpen" :space-id="corrected?.space_id ?? ''" :draft="draft" />
</template>

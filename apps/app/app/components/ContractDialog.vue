<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Account, Contract, ContractSuggestion } from '@fintrack/api-client'
import {
  contractForm,
  contractInput,
  emptyContract,
  suggestionForm,
  type ContractErrors,
} from '~/utils/contract'

// Adds a contract by hand, changes one, or confirms a suggestion with its values.
const props = defineProps<{
  accounts: Account[]
  contract: Contract | null
  suggestion: ContractSuggestion | null
}>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const notify = useNotify()
const { createContract, updateContract } = useMutations()

const form = ref(emptyContract())
const errors = ref<ContractErrors>({})
const failure = ref<unknown>(null)

watch(open, (value) => {
  if (!value) return
  if (props.contract) form.value = contractForm(locale.value, props.contract)
  else if (props.suggestion) form.value = suggestionForm(locale.value, props.suggestion)
  else form.value = emptyContract()
  errors.value = {}
  failure.value = null
})

const accountOptions = computed(() => [
  { value: '', label: t('contracts.dialog.chooseAccount') },
  ...props.accounts.map((account) => ({ value: account.id, label: account.name })),
])
const intervals = computed(() => [
  { value: 'monthly', label: t('contracts.interval.monthly') },
  { value: 'quarterly', label: t('contracts.interval.quarterly') },
  { value: 'yearly', label: t('contracts.interval.yearly') },
])
const units = computed(() => [
  { value: 'day', label: t('contracts.unit.day') },
  { value: 'week', label: t('contracts.unit.week') },
  { value: 'month', label: t('contracts.unit.month') },
])
const title = computed(() => {
  if (props.contract) return t('contracts.dialog.editTitle', { name: props.contract.name })
  if (props.suggestion) return t('contracts.dialog.confirmTitle', { name: props.suggestion.name })
  return t('contracts.add')
})

const noteId = useId()
const renewsId = useId()
const savingId = useId()

async function save() {
  const result = contractInput(locale.value, form.value, props.accounts)
  errors.value = result.errors
  failure.value = null
  if (!result.input) return
  try {
    if (props.contract) {
      await updateContract.mutateAsync({ id: props.contract.id, contract: result.input })
    } else await createContract.mutateAsync(result.input)
    open.value = false
    notify.success(t('contracts.dialog.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="title"
    :description="t('contracts.dialog.description')"
    :submit-label="contract ? t('form.save') : t('contracts.add')"
    :busy="createContract.isLoading.value || updateContract.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <TextField
      v-model="form.name"
      :label="t('contracts.field.name')"
      :error="errors.name"
      :maxlength="100"
      required
    />
    <SelectField
      v-model="form.account_id"
      :label="t('contracts.field.account')"
      :options="accountOptions"
      :error="errors.account_id"
    />
    <div class="grid gap-4 sm:grid-cols-2">
      <TextField
        v-model="form.amount"
        inputmode="decimal"
        :label="t('contracts.field.amount')"
        :error="errors.amount"
        :maxlength="30"
        required
      />
      <SelectField v-model="form.interval" :label="t('contracts.field.interval')" :options="intervals" />
    </div>
    <TextField
      v-model="form.next_due_on"
      type="date"
      :label="t('contracts.field.nextDue')"
      :error="errors.next_due_on"
      required
    />
    <TextField
      v-model="form.counterparty_name"
      :label="t('contracts.field.counterparty')"
      :hint="t('contracts.field.counterpartyHint')"
      :maxlength="200"
    />
    <TextField
      v-model="form.counterparty_iban"
      :label="t('contracts.field.iban')"
      :error="errors.counterparty_iban"
      :maxlength="50"
    />
    <div class="grid gap-4 sm:grid-cols-2">
      <TextField
        v-model="form.notice_count"
        inputmode="numeric"
        :label="t('contracts.field.noticeCount')"
        :hint="t('contracts.field.noticeHint')"
        :error="errors.notice_count"
        :maxlength="3"
      />
      <SelectField v-model="form.notice_unit" :label="t('contracts.field.noticeUnit')" :options="units" />
    </div>
    <TextField
      v-model="form.ends_on"
      type="date"
      :label="t('contracts.field.endsOn')"
      :hint="t('contracts.field.endsOnHint')"
      :error="errors.ends_on"
    />
    <UiField orientation="horizontal">
      <UiCheckbox
        :id="renewsId"
        :model-value="form.renews"
        @update:model-value="form.renews = $event === true"
      />
      <UiFieldLabel :for="renewsId">{{ t('contracts.field.renews') }}</UiFieldLabel>
    </UiField>
    <TextField
      v-if="form.renews"
      v-model="form.renewal_months"
      inputmode="numeric"
      :label="t('contracts.field.renewalMonths')"
      :hint="t('contracts.field.renewalHint')"
      :error="errors.renewal_months"
      :maxlength="3"
      required
    />
    <UiField>
      <UiFieldLabel :for="noteId">{{ t('contracts.field.priceNote') }}</UiFieldLabel>
      <UiTextarea :id="noteId" v-model="form.price_note" :maxlength="1000" />
    </UiField>
    <UiField orientation="horizontal">
      <UiCheckbox
        :id="savingId"
        :model-value="form.saving"
        @update:model-value="form.saving = $event === true"
      />
      <UiFieldLabel :for="savingId">{{ t('contracts.field.saving') }}</UiFieldLabel>
    </UiField>
  </FormDialog>
</template>

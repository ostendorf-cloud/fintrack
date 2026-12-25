<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Transaction } from '@fintrack/api-client'

// Enters a transaction by hand, or changes one that was entered so. The person chooses whether the
// money was spent or received instead of typing a sign.
const props = defineProps<{ accountId: string; transaction: Transaction | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const notify = useNotify()
const { addTransaction, changeTransaction } = useMutations()

const empty = () => ({ direction: 'spent', amount: '', date: today(), counterparty: '', purpose: '' })
const input = ref(empty())
const errors = ref<{ amount?: string; date?: string; counterparty?: string }>({})
const failure = ref<unknown>(null)

watch(open, (value) => {
  if (!value) return
  const entry = props.transaction
  input.value = entry
    ? {
        direction: isNegative(entry.amount) ? 'spent' : 'received',
        amount: amountInput(locale.value, entry.amount),
        date: entry.booking_date,
        counterparty: entry.counterparty_name,
        purpose: entry.purpose,
      }
    : empty()
  errors.value = {}
  failure.value = null
})

const directions = computed(() => [
  { value: 'spent', label: t('transactions.dialog.spent') },
  { value: 'received', label: t('transactions.dialog.received') },
])

async function save() {
  const amount = parseEnteredAmount(locale.value, input.value.amount)
  const counterparty = input.value.counterparty.trim()
  const purpose = input.value.purpose.trim()
  // The API takes a booking date up to one day ahead of its own.
  const latest = today(new Date(Date.now() + 86_400_000))
  errors.value = {
    amount: amount && /[1-9]/.test(amount) ? undefined : messageKey('transactions.dialog.amountInvalid'),
    date:
      input.value.date >= '1900-01-01' && input.value.date <= latest
        ? undefined
        : messageKey('transactions.dialog.dateInvalid'),
    counterparty: counterparty || purpose ? undefined : messageKey('transactions.dialog.nameOrPurpose'),
  }
  if (!amount || Object.values(errors.value).some(Boolean)) return
  const entry = {
    booking_date: input.value.date,
    amount: input.value.direction === 'spent' ? `-${amount}` : amount,
    counterparty_name: counterparty,
    purpose,
  }
  failure.value = null
  try {
    if (props.transaction) await changeTransaction.mutateAsync({ id: props.transaction.id, entry })
    else await addTransaction.mutateAsync({ account_id: props.accountId, ...entry })
    open.value = false
    notify.success(t('transactions.dialog.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="transaction ? t('transactions.dialog.editTitle') : t('transactions.add')"
    :description="t('transactions.dialog.description')"
    :submit-label="transaction ? t('form.save') : t('transactions.add')"
    :busy="addTransaction.isLoading.value || changeTransaction.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <SelectField
      v-model="input.direction"
      :label="t('transactions.dialog.direction')"
      :options="directions"
    />
    <TextField
      v-model="input.amount"
      :label="t('transactions.dialog.amount')"
      inputmode="decimal"
      :error="errors.amount"
      :maxlength="30"
      required
    />
    <TextField
      v-model="input.date"
      type="date"
      :label="t('transactions.dialog.date')"
      :error="errors.date"
      required
    />
    <TextField
      v-model="input.counterparty"
      :label="t('transactions.dialog.counterparty')"
      :hint="t('transactions.dialog.counterpartyHint')"
      :error="errors.counterparty"
      :maxlength="200"
    />
    <TextField v-model="input.purpose" :label="t('transactions.dialog.purpose')" :maxlength="1000" />
  </FormDialog>
</template>

<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Account } from '@cashflut/api-client'

// Sets what an account without a bank connection holds today.
const props = defineProps<{ account: Account }>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const notify = useNotify()
const { setBalance } = useMutations()

const amount = ref('')
const amountError = ref<string>()
const failure = ref<unknown>(null)

watch(open, (value) => {
  if (!value) return
  amount.value = ''
  amountError.value = undefined
  failure.value = null
})

async function save() {
  const value = parseEnteredAmount(locale.value, amount.value, { negative: true })
  amountError.value = value === null ? messageKey('accounts.add.balanceInvalid') : undefined
  if (value === null) return
  failure.value = null
  try {
    await setBalance.mutateAsync({ id: props.account.id, balance: { amount: value, date: today() } })
    open.value = false
    notify.success(t('account.setBalance.done'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('account.setBalance.action')"
    :description="t('account.setBalance.description')"
    :submit-label="t('form.save')"
    :busy="setBalance.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <TextField
      v-model="amount"
      :label="t('accounts.add.balance')"
      :hint="t('accounts.add.balanceHint')"
      :error="amountError"
      :maxlength="30"
      required
    />
  </FormDialog>
</template>

<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { accountKinds, type AccountKind } from '@cashflut/api-client'

// The dialog that adds an account kept by hand, and then opens it.
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const localePath = useLocalePath()
const notify = useNotify()
const { createAccount } = useMutations()

const empty = { name: '', kind: 'cash', currency: 'EUR', iban: '', balance: '' }
const input = ref({ ...empty })
const errors = ref<Partial<Record<keyof typeof empty, string>>>({})
const failure = ref<unknown>(null)

watch(open, (value) => {
  if (!value) return
  input.value = { ...empty }
  errors.value = {}
  failure.value = null
})

const kinds = computed(() => accountKinds.map((kind) => ({ value: kind, label: t(`accountKind.${kind}`) })))

// Cash has no IBAN, and a depot has a number of its own instead.
const hasIban = (kind: string) => kind !== 'cash' && kind !== 'depot'

async function add() {
  const name = input.value.name.trim()
  const kind = input.value.kind as AccountKind
  const currency = input.value.currency.trim().toUpperCase()
  const iban = hasIban(kind) ? normalizeIban(input.value.iban) : ''
  const balance = parseEnteredAmount(locale.value, input.value.balance, { negative: true })
  errors.value = {
    name: name ? undefined : messageKey('form.required'),
    currency: /^[A-Z]{3}$/.test(currency) ? undefined : messageKey('accounts.add.currencyInvalid'),
    iban: !iban || isIban(iban) ? undefined : messageKey('accounts.add.ibanInvalid'),
    balance: balance === null ? messageKey('accounts.add.balanceInvalid') : undefined,
  }
  if (balance === null || Object.values(errors.value).some(Boolean)) return
  failure.value = null
  try {
    const account = await createAccount.mutateAsync({
      name,
      kind,
      currency,
      balance,
      date: today(),
      ...(iban ? { iban } : {}),
    })
    open.value = false
    notify.success(t('accounts.add.done'))
    await navigateTo(localePath(`/accounts/${account.id}`))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('accounts.add.action')"
    :description="t('accounts.add.description')"
    :submit-label="t('accounts.add.action')"
    :busy="createAccount.isLoading.value"
    :failure="failure"
    @submit="add"
  >
    <TextField
      v-model="input.name"
      :label="t('accounts.add.name')"
      :error="errors.name"
      :maxlength="100"
      required
    />
    <SelectField v-model="input.kind" :label="t('account.details.kind')" :options="kinds" />
    <TextField
      v-model="input.currency"
      :label="t('accounts.add.currency')"
      :hint="t('accounts.add.currencyHint')"
      :error="errors.currency"
      :maxlength="3"
      required
    />
    <TextField
      v-if="hasIban(input.kind)"
      v-model="input.iban"
      :label="t('accounts.add.iban')"
      :hint="t('accounts.add.ibanHint')"
      :error="errors.iban"
      :maxlength="42"
    />
    <TextField
      v-model="input.balance"
      :label="t('accounts.add.balance')"
      :hint="t('accounts.add.balanceHint')"
      :error="errors.balance"
      :maxlength="30"
      required
    />
  </FormDialog>
</template>

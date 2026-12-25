<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// Picks a bank of a country, adds the connection and starts the consent.
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const textOf = useErrorText()
const notify = useNotify()
const { addConnection } = useMutations()
const consent = useConsent()

// The country lives in the address, so a reload shows the same list.
const country = computed(() => parseCountry(route.query.country) ?? 'DE')
const input = ref(country.value)
const inputError = ref<string>()
watch(country, (value) => (input.value = value))

const banks = useBanksQuery(country, true)
const names = computed(() => banks.data.value?.items.map((bank) => bank.name) ?? [])
const status = computed(() => pickViewStatus(banks.status.value, names.value.length))
const bank = ref('')
const bankError = ref(false)
watch(names, (list) => {
  if (!list.includes(bank.value)) bank.value = ''
})

function show() {
  const value = parseCountry(input.value)
  inputError.value = value ? undefined : messageKey('banks.add.countryInvalid')
  if (!value) return
  if (value === country.value) void banks.refetch()
  else void router.replace({ query: { ...route.query, country: value } })
}

async function connect() {
  bankError.value = !bank.value
  if (!bank.value) return
  try {
    const connection = await addConnection.mutateAsync({ bank_name: bank.value, bank_country: country.value })
    await consent.start(connection.id)
  } catch (error) {
    notify.failure(error)
  }
}

const options = computed(() => [
  { value: '', label: t('banks.add.choose') },
  ...names.value.map((name) => ({ value: name, label: name })),
])
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('banks.add.title') }}</h2>
      <UiCardDescription>{{ t('banks.add.text') }}</UiCardDescription>
    </UiCardHeader>
    <UiCardContent class="flex flex-col gap-4">
      <form novalidate class="flex flex-col items-start gap-3" @submit.prevent="show">
        <TextField
          v-model="input"
          class="max-w-xs"
          :label="t('banks.add.country')"
          :hint="t('banks.add.countryHint')"
          :error="inputError"
          :maxlength="2"
        />
        <UiButton type="submit" variant="outline" class="max-md:h-11">{{ t('banks.add.show') }}</UiButton>
      </form>

      <div v-if="status === 'loading'" role="status">
        <span class="sr-only">{{ t('states.loading') }}</span>
        <UiSkeleton class="h-9" />
      </div>
      <UiAlert v-else-if="status === 'error'" variant="destructive" role="alert">
        <UiAlertDescription>
          <p>{{ textOf(banks.error.value) }}</p>
          <UiButton variant="outline" size="sm" class="mt-3" @click="banks.refetch()">
            {{ t('states.error.retry') }}
          </UiButton>
        </UiAlertDescription>
      </UiAlert>
      <p v-else-if="status === 'empty'" class="text-sm text-muted-foreground">{{ t('banks.add.none') }}</p>
      <form v-else novalidate class="flex flex-col items-start gap-3" @submit.prevent="connect">
        <SelectField v-model="bank" :label="t('banks.add.bank')" :options="options" />
        <p v-if="bankError && !bank" role="alert" class="text-sm text-destructive">
          {{ t('banks.add.bankMissing') }}
        </p>
        <UiButton
          type="submit"
          class="max-md:h-11"
          :disabled="addConnection.isLoading.value || consent.busy.value"
        >
          {{ t('banks.add.connect') }}
        </UiButton>
      </form>
    </UiCardContent>
  </UiCard>
</template>

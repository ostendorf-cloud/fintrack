<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const session = useSessionStore()
const { money } = useFormat()
useHead({ title: () => t('netWorth.title') })

// The choice lives in the address. Net worth compares nothing, so that part of it stays out.
const running = today().slice(0, 7)
const choice = computed(() => parseChoice(route.query, running, !!session.me?.household))
function change(part: Partial<StatisticsChoice>) {
  const { compare: _, ...query } = choiceQuery({ ...choice.value, ...part })
  void router.replace({ query })
}
const view = computed({
  get: () => choice.value.view,
  set: (value: string) => change({ view: value as StatisticsView }),
})

const netWorth = useNetWorthQuery(choice)
const currencies = computed(() => netWorth.data.value?.currencies ?? [])
const shown = computed(
  () => currencies.value.find((item) => item.currency === choice.value.currency) ?? currencies.value[0],
)
const currency = computed({
  get: () => shown.value?.currency ?? '',
  set: (value: string) => change({ currency: value }),
})
const figures = computed(() => {
  const month = shown.value?.months.find((item) => item.month === choice.value.month)
  if (!month) return []
  return [
    { name: t('netWorth.figure.total'), value: month.amount },
    { name: t('netWorth.figure.assets'), value: month.assets },
    { name: t('netWorth.figure.debts'), value: month.debts },
  ]
})
const status = useViewState(netWorth, () => currencies.value.length)

const viewOptions = computed(() => [
  { value: 'person', label: t('statistics.filter.person') },
  { value: 'household', label: t('statistics.filter.household') },
])
const currencyOptions = computed(() =>
  currencies.value.map((item) => ({ value: item.currency, label: item.currency })),
)
</script>

<template>
  <ViewFrame
    :title="t('netWorth.title')"
    :status="status"
    :error="netWorth.error.value"
    :empty-title="t('netWorth.empty.title')"
    :empty-text="t('netWorth.empty.text')"
    @retry="netWorth.refetch()"
  >
    <template #filters>
      <div role="group" :aria-label="t('netWorth.filter')" class="flex flex-wrap items-end gap-3">
        <SelectField
          v-if="session.me?.household"
          v-model="view"
          class="w-full sm:w-44"
          :label="t('statistics.filter.view')"
          :options="viewOptions"
        />
        <MonthPicker :month="choice.month" :running="running" @change="change({ month: $event })" />
        <SelectField
          v-if="currencyOptions.length > 1"
          v-model="currency"
          class="w-full sm:w-32"
          :label="t('statistics.filter.currency')"
          :options="currencyOptions"
        />
      </div>
    </template>
    <template #empty-action>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="localePath('/')">{{ t('netWorth.empty.action') }}</NuxtLink>
      </UiButton>
    </template>

    <template v-if="shown">
      <p v-if="choice.month === running" class="text-sm text-muted-foreground">
        {{ t('statistics.running') }}
      </p>
      <dl v-if="figures.length > 0" class="grid gap-3 sm:grid-cols-3">
        <div
          v-for="item in figures"
          :key="item.name"
          class="flex min-w-0 flex-col gap-1 rounded-lg border p-4"
        >
          <dt class="text-sm text-muted-foreground">{{ item.name }}</dt>
          <dd class="text-lg font-semibold break-words tabular-nums">{{ money(item.value, currency) }}</dd>
        </div>
      </dl>
      <p v-else class="text-sm text-muted-foreground">{{ t('netWorth.noMonth') }}</p>
      <StatisticsBalances
        :key="currency"
        :balances="shown.months"
        :currency="currency"
        :title="t('netWorth.course.title')"
        :chart-label="t('netWorth.course.chart')"
        :series-name="t('netWorth.figure.total')"
      />
      <NetWorthAccounts :accounts="shown.accounts" :currency="currency" />
    </template>
  </ViewFrame>
</template>

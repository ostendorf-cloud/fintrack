<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const session = useSessionStore()
const { money, monthName } = useFormat()
useHead({ title: () => t('forecast.title') })

// The view and the currency live in the address. A forecast has no month and compares nothing.
const choice = computed(() => parseChoice(route.query, today().slice(0, 7), !!session.me?.household))
function change(part: Partial<StatisticsChoice>) {
  const { view, currency } = { ...choice.value, ...part }
  void router.replace({ query: currency ? { view, currency } : { view } })
}
const view = computed({
  get: () => choice.value.view,
  set: (value: string) => change({ view: value as StatisticsView }),
})

const forecast = useForecastQuery(view)
const currencies = computed(() => forecast.data.value?.currencies ?? [])
const shown = computed(
  () => currencies.value.find((item) => item.currency === choice.value.currency) ?? currencies.value[0],
)
const currency = computed({
  get: () => shown.value?.currency ?? '',
  set: (value: string) => change({ currency: value }),
})
const status = useViewState(forecast, () => currencies.value.length)

const amount = (value: string | null) =>
  value === null ? t('forecast.unknown') : money(value, currency.value)
const last = computed(() => shown.value?.months.at(-1))
const based = computed(() => {
  const usual = shown.value?.usual
  if (!usual) return []
  return [
    { name: t('forecast.based.income'), value: usual.income },
    { name: t('forecast.based.spending'), value: usual.spending },
    { name: t('forecast.based.saved'), value: usual.saved },
    { name: t('forecast.based.moved'), value: usual.moved },
    { name: t('forecast.based.contracts'), value: usual.contracts },
  ]
})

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
    :title="t('forecast.title')"
    :description="t('forecast.description')"
    :status="status"
    :error="forecast.error.value"
    :empty-title="t('forecast.empty.title')"
    :empty-text="t('forecast.empty.text')"
    @retry="forecast.refetch()"
  >
    <template #filters>
      <div role="group" :aria-label="t('forecast.filter')" class="flex flex-wrap items-end gap-3">
        <SelectField
          v-if="session.me?.household"
          v-model="view"
          class="w-full sm:w-44"
          :label="t('statistics.filter.view')"
          :options="viewOptions"
        />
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
        <NuxtLink :to="localePath('/')">{{ t('forecast.empty.action') }}</NuxtLink>
      </UiButton>
    </template>

    <template v-if="shown">
      <dl class="grid gap-3 sm:grid-cols-3">
        <div class="flex min-w-0 flex-col gap-1 rounded-lg border p-4">
          <dt class="text-sm text-muted-foreground">{{ t('forecast.figure.balance') }}</dt>
          <dd class="text-lg font-semibold break-words tabular-nums">{{ amount(shown.balance) }}</dd>
        </div>
        <template v-if="last">
          <div class="flex min-w-0 flex-col gap-1 rounded-lg border p-4">
            <dt class="text-sm text-muted-foreground">
              {{ t('forecast.figure.end', { month: monthName(last.month) }) }}
            </dt>
            <dd class="text-lg font-semibold break-words tabular-nums">{{ amount(last.amount) }}</dd>
            <dd class="text-sm break-words text-muted-foreground">
              {{ t('forecast.between', { low: amount(last.low), high: amount(last.high) }) }}
            </dd>
          </div>
          <div class="flex min-w-0 flex-col gap-1 rounded-lg border p-4">
            <dt class="text-sm text-muted-foreground">{{ t('forecast.figure.left') }}</dt>
            <dd class="text-lg font-semibold break-words tabular-nums">
              {{ amount(shown.left_per_month) }}
            </dd>
          </div>
        </template>
      </dl>
      <p v-if="shown.accounts_missing > 0" class="text-sm text-muted-foreground">
        {{ t('forecast.missing', shown.accounts_missing) }}
      </p>

      <template v-if="shown.months.length > 0 && shown.balance !== null">
        <ForecastCourse
          :key="currency"
          :balance="shown.balance"
          :months="shown.months"
          :currency="currency"
        />
        <section class="flex min-w-0 flex-col gap-3" aria-labelledby="forecast-based">
          <h2 id="forecast-based" class="font-semibold">{{ t('forecast.based.title') }}</h2>
          <p class="text-sm text-muted-foreground">
            {{ t('forecast.based.text', shown.full_months) }}
          </p>
          <dl class="divide-y rounded-lg border bg-card">
            <div v-for="item in based" :key="item.name" class="flex flex-wrap justify-between gap-x-4 p-3">
              <dt>{{ item.name }}</dt>
              <dd class="tabular-nums">{{ amount(item.value) }}</dd>
            </div>
          </dl>
        </section>
      </template>
      <p v-else class="rounded-lg border border-dashed p-4">
        {{ shown.balance === null ? t('forecast.noBalance') : t('forecast.tooShort') }}
      </p>
    </template>
  </ViewFrame>
</template>

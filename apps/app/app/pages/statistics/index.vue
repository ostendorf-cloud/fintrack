<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronLeft, ChevronRight } from '@lucide/vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const session = useSessionStore()
const { monthName } = useFormat()
useHead({ title: () => t('statistics.title') })

// The choice lives in the address, so a reload and the way back from a list show the same figures.
const running = today().slice(0, 7)
const choice = computed(() => parseChoice(route.query, running, !!session.me?.household))
function change(part: Partial<StatisticsChoice>) {
  void router.replace({ query: choiceQuery({ ...choice.value, ...part }) })
}
const view = computed({
  get: () => choice.value.view,
  set: (value: string) => change({ view: value as StatisticsView }),
})

const statistics = useStatisticsQuery(choice)
const currencies = computed(() => statistics.data.value?.currencies ?? [])
const shown = computed(
  () => currencies.value.find((item) => item.currency === choice.value.currency) ?? currencies.value[0],
)
const currency = computed({
  get: () => shown.value?.currency ?? '',
  set: (value: string) => change({ currency: value }),
})
// The lists behind the figures need the currency that is shown.
const linked = computed(() => ({ ...choice.value, currency: currency.value }))
const figures = computed(() => shown.value?.months.find((item) => item.month === choice.value.month))
const status = useViewState(statistics, () => currencies.value.length)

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
    :title="t('statistics.title')"
    :status="status"
    :error="statistics.error.value"
    :empty-title="t('statistics.empty.title')"
    :empty-text="t('statistics.empty.text')"
    @retry="statistics.refetch()"
  >
    <template #filters>
      <div role="group" :aria-label="t('statistics.filter.label')" class="flex flex-wrap items-end gap-3">
        <SelectField
          v-if="session.me?.household"
          v-model="view"
          class="w-full sm:w-44"
          :label="t('statistics.filter.view')"
          :options="viewOptions"
        />
        <div class="flex w-full items-center gap-2 sm:w-auto">
          <UiButton
            variant="outline"
            size="icon"
            class="max-md:size-11"
            :aria-label="t('statistics.filter.previousMonth')"
            @click="change({ month: addMonths(choice.month, -1) })"
          >
            <ChevronLeft aria-hidden="true" />
          </UiButton>
          <p class="min-w-36 flex-1 text-center font-medium" aria-live="polite">
            <span class="sr-only">{{ t('statistics.filter.month') }}: </span>{{ monthName(choice.month) }}
          </p>
          <UiButton
            variant="outline"
            size="icon"
            class="max-md:size-11"
            :aria-label="t('statistics.filter.nextMonth')"
            :disabled="choice.month >= running"
            @click="change({ month: addMonths(choice.month, 1) })"
          >
            <ChevronRight aria-hidden="true" />
          </UiButton>
        </div>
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
        <NuxtLink :to="localePath('/bank-access')">{{ t('statistics.empty.action') }}</NuxtLink>
      </UiButton>
    </template>

    <template v-if="shown">
      <p v-if="choice.month === running" class="text-sm text-muted-foreground">
        {{ t('statistics.running') }}
      </p>
      <StatisticsFigures v-if="figures" :figures="figures" :currency="currency" :choice="linked" />
      <StatisticsMonths
        v-if="shown.months.length > 0"
        :key="currency"
        :months="shown.months"
        :currency="currency"
        :choice="linked"
      />
      <StatisticsCategories
        :categories="shown.categories"
        :currency="currency"
        :average-months="shown.average_months"
        :choice="linked"
        @compare="change({ compare: $event as Comparison })"
      />
      <StatisticsBalances :key="currency" :balances="shown.balances" :currency="currency" />
      <StatisticsCounterparties
        :counterparties="shown.counterparties"
        :currency="currency"
        :choice="linked"
      />
    </template>
  </ViewFrame>
</template>

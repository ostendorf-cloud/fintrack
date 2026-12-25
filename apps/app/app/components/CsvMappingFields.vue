<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { CsvMapping } from '@cashflut/api-client'

// How a CSV file is read: its form and the column of each field.
const props = defineProps<{ columns: string[] }>()
const mapping = defineModel<CsvMapping>({ required: true })
const { t } = useI18n()

const fields = [
  'booking_date',
  'value_date',
  'amount',
  'direction',
  'debit',
  'credit',
  'currency',
  'counterparty_name',
  'counterparty_iban',
  'purpose',
] as const

const columnOptions = computed(() => [
  { value: '', label: t('import.mapping.none') },
  ...props.columns.map((column) => ({ value: column, label: column })),
])
const choose = computed(() => ({ value: '', label: t('import.mapping.choose') }))
const delimiters = computed(() => [
  { value: ';', label: t('import.mapping.semicolon') },
  { value: ',', label: t('import.mapping.comma') },
  { value: '\t', label: t('import.mapping.tab') },
])
const dateFormats = computed(() => [
  choose.value,
  ...['YYYY-MM-DD', 'DD.MM.YYYY', 'DD.MM.YY', 'DD/MM/YYYY', 'MM/DD/YYYY'].map((value) => ({
    value,
    label: value,
  })),
])
const decimalSeparators = computed(() => [
  choose.value,
  { value: ',', label: t('import.mapping.decimalComma') },
  { value: '.', label: t('import.mapping.decimalDot') },
])

function set(change: CsvMapping) {
  mapping.value = { ...mapping.value, ...change }
}

// Another header line or separator gives other names, so the API suggests the columns again.
function reshape(change: CsvMapping) {
  const { header_line, delimiter, date_format, decimal_separator } = mapping.value
  mapping.value = { header_line, delimiter, date_format, decimal_separator, ...change }
}
</script>

<template>
  <div class="grid gap-4 sm:grid-cols-2">
    <TextField
      :model-value="String(mapping.header_line ?? '')"
      :label="t('import.mapping.headerLine')"
      inputmode="numeric"
      :maxlength="2"
      @update:model-value="reshape({ header_line: Number.parseInt($event, 10) || undefined })"
    />
    <SelectField
      :model-value="mapping.delimiter ?? ''"
      :label="t('import.mapping.delimiter')"
      :options="delimiters"
      @update:model-value="reshape({ delimiter: $event })"
    />
    <SelectField
      :model-value="mapping.date_format ?? ''"
      :label="t('import.mapping.dateFormat')"
      :options="dateFormats"
      @update:model-value="set({ date_format: $event })"
    />
    <SelectField
      :model-value="mapping.decimal_separator ?? ''"
      :label="t('import.mapping.decimal')"
      :options="decimalSeparators"
      @update:model-value="set({ decimal_separator: $event })"
    />
    <SelectField
      v-for="field in fields"
      :key="field"
      :model-value="mapping[field] ?? ''"
      :label="t(`import.field.${field}`)"
      :options="columnOptions"
      @update:model-value="set({ [field]: $event })"
    />
  </div>
</template>

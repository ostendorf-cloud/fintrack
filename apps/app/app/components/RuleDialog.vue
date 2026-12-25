<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { CategoryRule, CategoryRulePreview } from '@fintrack/api-client'
import { emptyRule, ruleInput, type RuleErrors, type RuleForm } from '~/utils/rule'

// Creates or changes a rule of one space, with a preview of what saving it does.
const props = defineProps<{ spaceId: string; rule?: CategoryRule | null; draft?: Partial<RuleForm> }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { day, signedMoney, decimal } = useFormat()
const { options, name } = useCategories()
const { saveRule, previewRule } = useMutations()

const form = reactive<RuleForm>({ ...emptyRule })
const errors = ref<RuleErrors>({})
const failure = ref<unknown>(null)
const preview = ref<CategoryRulePreview | null>(null)
// The input the preview shows.
const previewed = ref('')

watch(open, (value) => {
  if (!value) return
  const rule = props.rule
  Object.assign(form, emptyRule, props.draft)
  if (rule) {
    Object.assign(form, {
      category_id: rule.category_id,
      priority: String(rule.priority),
      counterparty: rule.counterparty ?? '',
      counterparty_iban: rule.counterparty_iban ?? '',
      purpose: rule.purpose ?? '',
      amount_min: rule.amount_min ? decimal(rule.amount_min) : '',
      amount_max: rule.amount_max ? decimal(rule.amount_max) : '',
      merchant_category_code: rule.merchant_category_code ?? '',
    })
  }
  errors.value = {}
  failure.value = null
  preview.value = null
})

const choices = computed(() => [{ value: '', label: t('rule.field.choose') }, ...options(props.spaceId)])
const outdated = computed(() => JSON.stringify(ruleInput(form).input) !== previewed.value)

function check() {
  const result = ruleInput(form)
  errors.value = result.errors
  failure.value = null
  return result.input
}

async function show() {
  const input = check()
  if (!input) return
  try {
    preview.value = await previewRule.mutateAsync({ ...input, rule_id: props.rule?.id ?? null })
    previewed.value = JSON.stringify(input)
  } catch (error) {
    preview.value = null
    failure.value = error
  }
}

async function save() {
  const input = check()
  if (!input) return
  try {
    await saveRule.mutateAsync({ id: props.rule?.id, rule: input })
    open.value = false
    notify.success(t('rule.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="rule ? t('rule.edit') : t('rule.create')"
    :description="t('rule.description')"
    :submit-label="t('rule.save')"
    :busy="saveRule.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <UiAlert v-if="errors.conditions" variant="destructive" role="alert">
      <UiAlertDescription>{{ t(errors.conditions) }}</UiAlertDescription>
    </UiAlert>
    <SelectField v-model="form.category_id" :label="t('rule.field.category')" :options="choices" />
    <p v-if="errors.category_id" role="alert" class="text-sm text-destructive">
      {{ t(errors.category_id) }}
    </p>
    <TextField v-model="form.counterparty" :label="t('rule.field.counterparty')" :maxlength="200" />
    <TextField
      v-model="form.counterparty_iban"
      :label="t('rule.field.iban')"
      :error="errors.counterparty_iban"
      :maxlength="50"
    />
    <TextField v-model="form.purpose" :label="t('rule.field.purpose')" :maxlength="200" />
    <div class="grid gap-4 sm:grid-cols-2">
      <TextField
        v-model="form.amount_min"
        inputmode="decimal"
        :label="t('rule.field.amountMin')"
        :error="errors.amount_min"
        :hint="t('rule.field.amountHint')"
        :maxlength="20"
      />
      <TextField
        v-model="form.amount_max"
        inputmode="decimal"
        :label="t('rule.field.amountMax')"
        :error="errors.amount_max"
        :maxlength="20"
      />
    </div>
    <TextField
      v-model="form.merchant_category_code"
      inputmode="numeric"
      :label="t('rule.field.code')"
      :hint="t('rule.field.codeHint')"
      :error="errors.merchant_category_code"
      :maxlength="4"
    />
    <TextField
      v-model="form.priority"
      inputmode="numeric"
      :label="t('rule.field.priority')"
      :hint="t('rule.field.priorityHint')"
      :error="errors.priority"
      :maxlength="4"
      required
    />

    <div class="flex flex-col gap-3">
      <div>
        <UiButton
          type="button"
          variant="outline"
          class="max-md:h-11"
          :disabled="previewRule.isLoading.value"
          @click="show"
        >
          {{ t('rule.preview.action') }}
        </UiButton>
      </div>
      <div role="status" class="text-sm">
        <template v-if="preview">
          <p v-if="outdated" class="font-medium">{{ t('rule.preview.outdated') }}</p>
          <p>{{ t('rule.preview.matched', preview.matched) }}</p>
          <p>{{ t('rule.preview.changed', preview.changed) }}</p>
        </template>
      </div>
      <ul
        v-if="preview && preview.items.length > 0"
        tabindex="0"
        :aria-label="t('rule.preview.list')"
        class="max-h-60 divide-y overflow-y-auto rounded-md border text-sm"
      >
        <li v-for="item in preview.items" :key="item.transaction.id" class="flex flex-col gap-0.5 p-3">
          <p class="flex flex-wrap justify-between gap-x-3">
            <span class="min-w-0 font-medium break-words">
              {{ item.transaction.counterparty_name || t('transactions.noCounterparty') }}
            </span>
            <span class="tabular-nums">
              {{ signedMoney(item.transaction.amount, item.transaction.currency) }}
            </span>
          </p>
          <p class="text-muted-foreground">
            {{ day(item.transaction.booking_date) }} · {{ name(item.transaction.category_id) }} ·
            {{ item.changed ? t('rule.preview.changes') : t('rule.preview.stays') }}
          </p>
        </li>
      </ul>
    </div>
  </FormDialog>
</template>

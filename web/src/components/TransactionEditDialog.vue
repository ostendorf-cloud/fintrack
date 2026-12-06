<script setup lang="ts">
// Edit category, project, tax flag and tags of one transaction, or turn the transaction
// into a rule. The patch names only the fields the user changed: a patch adds every named
// field to manual_fields, which stops rules from touching it, so an untouched field must
// stay out of the body.
import {
  GovueButton,
  GovueCheckbox,
  GovueDialog,
  GovueField,
  GovueInput,
  GovueSelect,
  isApiError,
  useToasts,
} from '@ostendorf-cloud/govue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import { useApi } from '../api/key'
import type { RuleMatch, TaxFlag, Transaction, TransactionPatch } from '../api/types'
import { counterparty, type Lookups } from '../lib/lookups'

/** A select cannot hold the empty string as a value, so "none" gets a marker. */
const NONE = '__none__'
/** A new rule runs after the rules the owner ordered by hand. */
const RULE_PRIORITY = 100

const props = defineProps<{ transaction: Transaction | null; lookups: Lookups }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ saved: [transaction: Transaction] }>()

const { t } = useI18n()
const api = useApi()
const toasts = useToasts()

const category = ref(NONE)
const project = ref(NONE)
const taxOn = ref(false)
const taxYear = ref('')
const taxNote = ref('')
const tagIds = ref<string[]>([])
const saving = ref(false)
const creatingRule = ref(false)
const failure = ref('')

watch(
  () => props.transaction,
  (transaction) => {
    failure.value = ''
    category.value = transaction?.category_id ?? NONE
    project.value = transaction?.project_id ?? NONE
    taxOn.value = transaction?.tax_flag != null
    taxYear.value = String(
      transaction?.tax_flag?.tax_year ?? transaction?.booking_date.slice(0, 4) ?? '',
    )
    taxNote.value = transaction?.tax_flag?.note ?? ''
    tagIds.value = [...(transaction?.tag_ids ?? [])]
  },
  { immediate: true },
)

const categoryOptions = computed(() => [
  { value: NONE, label: t('transactions.edit.noCategory') },
  ...props.lookups.categories.map((c) => ({ value: c.id, label: c.name })),
])
const projectOptions = computed(() => [
  { value: NONE, label: t('transactions.edit.noProject') },
  ...props.lookups.projects.map((p) => ({ value: p.id, label: p.name })),
])

const yearError = computed(() => {
  if (!taxOn.value) {
    return undefined
  }
  return /^\d{4}$/.test(taxYear.value.trim()) ? undefined : t('transactions.edit.taxYearInvalid')
})

const chosenTax = computed<TaxFlag | null>(() =>
  taxOn.value && yearError.value === undefined
    ? { tax_year: Number(taxYear.value.trim()), note: taxNote.value.trim() }
    : null,
)
const chosenCategory = computed(() => (category.value === NONE ? null : category.value))
const chosenProject = computed(() => (project.value === NONE ? null : project.value))

function sameTags(a: string[], b: string[]): boolean {
  return a.length === b.length && [...a].sort().join() === [...b].sort().join()
}

/** buildPatch lists the fields that differ from the transaction. */
function buildPatch(transaction: Transaction): TransactionPatch {
  const patch: TransactionPatch = {}
  if (chosenCategory.value !== transaction.category_id) {
    patch.category_id = chosenCategory.value
  }
  if (chosenProject.value !== transaction.project_id) {
    patch.project_id = chosenProject.value
  }
  const before = transaction.tax_flag
  const after = chosenTax.value
  if (
    before?.tax_year !== after?.tax_year ||
    (before?.note ?? '') !== (after?.note ?? '') ||
    (before === null) !== (after === null)
  ) {
    patch.tax_flag = after
  }
  if (!sameTags(tagIds.value, transaction.tag_ids)) {
    patch.tag_ids = tagIds.value
  }
  return patch
}

function errorText(error: unknown): string {
  return isApiError(error) && error.isTransport
    ? t('transactions.edit.networkError')
    : t('transactions.edit.error')
}

async function save(): Promise<void> {
  const transaction = props.transaction
  if (transaction === null || yearError.value !== undefined) {
    return
  }
  const patch = buildPatch(transaction)
  if (Object.keys(patch).length === 0) {
    open.value = false
    return
  }
  saving.value = true
  failure.value = ''
  try {
    emit('saved', await api.patchTransaction(transaction.id, patch))
    open.value = false
  } catch (error) {
    failure.value = errorText(error)
  } finally {
    saving.value = false
  }
}

/** The rule matches on the other side of the booking, or on the remittance when the
 *  booking names nobody. It carries the category, project and tax flag as chosen above. */
function ruleMatch(transaction: Transaction): RuleMatch {
  const name = counterparty(transaction)
  if (name === '') {
    return { remittance_contains: transaction.remittance }
  }
  return transaction.amount.startsWith('-') && transaction.creditor !== ''
    ? { creditor: name }
    : { debtor: name }
}

const canCreateRule = computed(
  () =>
    yearError.value === undefined &&
    (chosenCategory.value !== null || chosenProject.value !== null || chosenTax.value !== null) &&
    props.transaction !== null &&
    (counterparty(props.transaction) !== '' || props.transaction.remittance !== ''),
)

async function createRule(): Promise<void> {
  const transaction = props.transaction
  if (transaction === null || !canCreateRule.value) {
    return
  }
  creatingRule.value = true
  failure.value = ''
  try {
    await api.createRule({
      match: ruleMatch(transaction),
      category_id: chosenCategory.value,
      project_id: chosenProject.value,
      tax_flag: chosenTax.value,
      priority: RULE_PRIORITY,
    })
    toasts.notify({ kind: 'success', title: t('transactions.edit.ruleCreated') })
  } catch (error) {
    failure.value = errorText(error)
  } finally {
    creatingRule.value = false
  }
}
</script>

<template>
  <GovueDialog
    v-model:open="open"
    :title="t('transactions.edit.title')"
    :description="transaction ? counterparty(transaction) || transaction.remittance : undefined"
    size="lg"
  >
    <form v-if="transaction" class="flex flex-col gap-4" novalidate @submit.prevent="save">
      <GovueField :label="t('transactions.edit.category')">
        <GovueSelect v-model="category" :options="categoryOptions" />
      </GovueField>
      <GovueField :label="t('transactions.edit.project')">
        <GovueSelect v-model="project" :options="projectOptions" />
      </GovueField>

      <fieldset class="flex flex-col gap-2">
        <legend class="text-sm font-medium text-text">{{ t('transactions.edit.tags') }}</legend>
        <p v-if="lookups.tags.length === 0" class="text-sm text-text-muted">
          {{ t('transactions.edit.noTags') }}
        </p>
        <div class="flex flex-wrap gap-x-4">
          <GovueCheckbox
            v-for="tag in lookups.tags"
            :key="tag.id"
            :label="tag.name"
            :model-value="tagIds.includes(tag.id)"
            @update:model-value="
              (on: boolean) =>
                (tagIds = on ? [...tagIds, tag.id] : tagIds.filter((id) => id !== tag.id))
            "
          />
        </div>
      </fieldset>

      <GovueCheckbox v-model="taxOn" :label="t('transactions.edit.taxFlag')" />
      <div v-if="taxOn" class="grid gap-4 sm:grid-cols-[8rem_1fr]">
        <GovueField :label="t('transactions.edit.taxYear')" :error="yearError" required>
          <GovueInput v-model="taxYear" inputmode="numeric" />
        </GovueField>
        <GovueField :label="t('transactions.edit.taxNote')">
          <GovueInput v-model="taxNote" />
        </GovueField>
      </div>

      <p v-if="failure" role="alert" class="text-danger-text">{{ failure }}</p>

      <div class="flex flex-wrap justify-between gap-2">
        <GovueButton
          variant="secondary"
          :disabled="!canCreateRule"
          :loading="creatingRule"
          :loading-label="t('transactions.edit.creatingRule')"
          @click="createRule"
        >
          {{ t('transactions.edit.createRule') }}
        </GovueButton>
        <div class="flex gap-2">
          <GovueButton variant="quiet" @click="open = false">
            {{ t('transactions.edit.cancel') }}
          </GovueButton>
          <GovueButton
            type="submit"
            variant="primary"
            :loading="saving"
            :loading-label="t('transactions.edit.saving')"
          >
            {{ t('transactions.edit.save') }}
          </GovueButton>
        </div>
      </div>
      <p class="text-sm text-text-muted">{{ t('transactions.edit.ruleHint') }}</p>
    </form>
  </GovueDialog>
</template>

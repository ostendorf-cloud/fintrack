<script setup lang="ts">
// The accounts with their latest balance and the share that enters the statistics. The
// share is a percentage string from the API and is shown as sent, formatted by Intl.
// The balances route names no order, so the view asks for a recent window with `from` and
// takes the newest as_of of the first page. It says so when the window holds more rows than
// that page or none at all.
import {
  GovueBadge,
  GovueButton,
  GovueEmptyState,
  GovueField,
  GovueInput,
  GovuePage,
  isApiError,
} from '@ostendorf-cloud/govue'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import { useApi } from '../api/key'
import type { Account, Balance } from '../api/types'
import LoadState from '../components/LoadState.vue'
import { compareDecimal, isDecimal } from '../lib/money'
import { useFormat } from '../lib/useFormat'
import { useLoad } from '../lib/useLoad'

/** Days back the balance window reaches. */
const WINDOW_DAYS = 90
const DAY_MS = 86_400_000

const { t } = useI18n()
const api = useApi()
const format = useFormat()

interface Row {
  account: Account
  balance: Balance | undefined
  /** The window holds more balances than the one page the view read. */
  more: boolean
}

/** latestBalance reads one page of the window and keeps the newest as_of. An ISO date
 *  sorts as text. */
async function latestBalance(id: string, from: string): Promise<Omit<Row, 'account'>> {
  const answer = await api.listBalances(id, { from, limit: 500 })
  let latest: Balance | undefined
  for (const balance of answer.items) {
    if (latest === undefined || balance.as_of > latest.as_of) {
      latest = balance
    }
  }
  return { balance: latest, more: answer.next_cursor !== undefined }
}

/** The account list was longer than the 500 rows read. */
const listCut = ref(false)

const state = useLoad(async (): Promise<Row[]> => {
  const from = new Date(Date.now() - WINDOW_DAYS * DAY_MS).toISOString().slice(0, 10)
  const page = await api.listAccounts({ limit: 500 })
  listCut.value = page.next_cursor !== undefined
  const accounts = page.items
  const latest = await Promise.all(accounts.map((account) => latestBalance(account.id, from)))
  return accounts.map((account, index) => ({ account, ...latest[index] }))
})

const rows = computed(() => state.data.value ?? [])
const anyMore = computed(() => rows.value.some((row) => row.more))

// Inline edit of the share. A patch names only the share.
const editing = ref<string | null>(null)
const draft = ref('')
const saving = ref(false)
const failure = ref('')

const draftError = computed(() => {
  const text = draft.value.trim()
  // The contract allows "0.01" to "100".
  const valid =
    isDecimal(text) &&
    !text.startsWith('-') &&
    !text.startsWith('+') &&
    compareDecimal(text, '0.01') >= 0 &&
    compareDecimal(text, '100') <= 0
  return valid ? undefined : t('accounts.share.invalid')
})

function startEdit(account: Account): void {
  editing.value = account.id
  draft.value = account.share_percent
  failure.value = ''
}

function cancelEdit(): void {
  editing.value = null
  failure.value = ''
}

async function saveShare(account: Account): Promise<void> {
  if (draftError.value !== undefined) {
    return
  }
  saving.value = true
  failure.value = ''
  try {
    const updated = await api.patchAccount(account.id, { share_percent: draft.value.trim() })
    state.data.value = rows.value.map((row) =>
      row.account.id === account.id ? { ...row, account: updated } : row,
    )
    editing.value = null
  } catch (error) {
    failure.value =
      isApiError(error) && error.isTransport
        ? t('accounts.share.networkError')
        : t('accounts.share.error')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <GovuePage width="shell" :title="t('accounts.title')" :lead="t('accounts.lead')">
    <LoadState
      :loading="state.loading.value"
      :failed="state.failed.value"
      :request-id="state.requestId.value"
      @retry="state.reload"
    >
      <GovueEmptyState
        v-if="rows.length === 0"
        :title="t('accounts.empty.title')"
        :description="t('accounts.empty.description')"
      />
      <template v-else>
        <div class="overflow-x-auto">
          <table class="w-full text-left text-text">
            <caption class="sr-only">
              {{
                t('accounts.title')
              }}
            </caption>
            <thead class="border-b border-border-strong text-sm text-text-muted">
              <tr>
                <th scope="col" class="py-2 pr-4 font-medium">{{ t('accounts.columns.name') }}</th>
                <th scope="col" class="py-2 pr-4 font-medium">{{ t('accounts.columns.kind') }}</th>
                <th scope="col" class="py-2 pr-4 text-right font-medium">
                  {{ t('accounts.columns.share') }}
                </th>
                <th scope="col" class="py-2 text-right font-medium">
                  {{ t('accounts.columns.balance') }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in rows" :key="row.account.id" class="border-b border-border">
                <th scope="row" class="py-3 pr-4 font-medium">
                  {{ row.account.name }}
                  <GovueBadge v-if="row.account.archived" class="ml-2">
                    {{ t('accounts.archived') }}
                  </GovueBadge>
                </th>
                <td class="py-3 pr-4">{{ t(`accounts.kind.${row.account.kind}`) }}</td>
                <td class="py-3 pr-4 text-right tabular-nums">
                  <form
                    v-if="editing === row.account.id"
                    class="flex flex-col items-end gap-2"
                    novalidate
                    @submit.prevent="saveShare(row.account)"
                  >
                    <GovueField
                      :label="t('accounts.share.label', { name: row.account.name })"
                      :error="draftError"
                      :hint="t('accounts.share.hint')"
                    >
                      <GovueInput v-model="draft" inputmode="decimal" />
                    </GovueField>
                    <p v-if="failure" role="alert" class="text-danger-text">{{ failure }}</p>
                    <div class="flex gap-2">
                      <GovueButton variant="quiet" @click="cancelEdit">
                        {{ t('accounts.share.cancel') }}
                      </GovueButton>
                      <GovueButton
                        type="submit"
                        variant="primary"
                        :loading="saving"
                        :loading-label="t('accounts.share.saving')"
                      >
                        {{ t('accounts.share.save') }}
                      </GovueButton>
                    </div>
                  </form>
                  <template v-else>
                    {{ format.percent(row.account.share_percent) }}
                    <GovueButton
                      variant="quiet"
                      :aria-label="t('accounts.share.edit', { name: row.account.name })"
                      @click="startEdit(row.account)"
                    >
                      {{ t('accounts.share.editButton') }}
                    </GovueButton>
                  </template>
                </td>
                <td class="py-3 text-right tabular-nums">
                  <template v-if="row.balance">
                    {{ format.money(row.balance.amount, row.balance.currency) }}
                    <span class="block text-sm text-text-muted">
                      {{ t('accounts.asOf', { date: format.date(row.balance.as_of) }) }}
                    </span>
                  </template>
                  <span v-else class="text-text-muted">
                    {{ t('accounts.noBalance', { days: WINDOW_DAYS }) }}
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="listCut" class="mt-4 text-sm text-text-muted">
          {{ t('accounts.listCut') }}
        </p>
        <p v-if="anyMore" class="mt-4 text-sm text-text-muted">
          {{ t('accounts.windowMore', { days: WINDOW_DAYS }) }}
        </p>
      </template>
    </LoadState>
  </GovuePage>
</template>

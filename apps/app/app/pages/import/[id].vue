<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ArrowLeft, CircleAlert } from '@lucide/vue'
import { ApiError, type CsvMapping, type ImportPreview } from '@fintrack/api-client'

// Imports a bank file into an account: choose the file, check the columns, look at the preview,
// import. The file stays in the browser until the import, and the server does not keep it.
const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
const session = useSessionStore()
const notify = useNotify()
const textOf = useErrorText()
const { money, signedMoney, day } = useFormat()
const { previewImport, createImport } = useMutations()

const id = computed(() => String(route.params.id))
const query = useAccountQuery(id)
const account = computed(() => query.data.value)
const manager = computed(() => account.value?.managed_by.user_id === session.me?.id)
const status = computed<ViewStatus>(() => {
  if (!account.value && isNotFound(query.error.value)) return 'empty'
  if (account.value && !manager.value) return 'empty'
  return pickViewStatus(query.status.value, account.value ? 1 : 0)
})
useHead({ title: () => t('import.title') })

/** The most bytes of a file, as the API takes it. */
const maxBytes = 10 * 1024 * 1024
const step = 50

const file = shallowRef<File | null>(null)
const fileError = ref<string>()
const preview = ref<ImportPreview | null>(null)
const mapping = ref<CsvMapping>({})
/** The columns of the preview that is shown. */
const previewed = ref('')
const selected = ref(new Set<number>())
const shown = ref(step)
const keep = ref(true)
const failure = ref<unknown>(null)
const changed = ref(false)

const busy = computed(() => previewImport.isLoading.value || createImport.isLoading.value)
const edited = computed(() => !!preview.value?.mapping && JSON.stringify(mapping.value) !== previewed.value)
const doubtful = computed(() => preview.value?.doubtful ?? [])
const count = computed(() => (preview.value?.counts.new ?? 0) + selected.value.size)
const allSelected = computed(() => doubtful.value.length > 0 && selected.value.size === doubtful.value.length)

async function load(chosen?: CsvMapping) {
  const current = file.value
  if (!current) return
  failure.value = null
  try {
    const result = await previewImport.mutateAsync({ id: id.value, file: current, mapping: chosen })
    // Another file was chosen in the meantime.
    if (current !== file.value) return
    preview.value = result
    mapping.value = { ...result.mapping }
    previewed.value = JSON.stringify(mapping.value)
    const rows = new Set(result.doubtful.map((doubt) => doubt.row.row))
    selected.value = new Set([...selected.value].filter((row) => rows.has(row)))
    shown.value = step
  } catch (error) {
    if (current !== file.value) return
    preview.value = null
    failure.value = error
  }
}

function choose(next: File | null) {
  file.value = null
  preview.value = null
  selected.value = new Set()
  failure.value = null
  changed.value = false
  fileError.value = next && next.size > maxBytes ? messageKey('import.file.tooLarge') : undefined
  if (!next || fileError.value) return
  file.value = next
  void load()
}

async function update() {
  selected.value = new Set()
  changed.value = false
  await load(mapping.value)
}

function select(row: number, on: boolean) {
  const next = new Set(selected.value)
  if (on) next.add(row)
  else next.delete(row)
  selected.value = next
}

function selectAll(on: boolean) {
  selected.value = new Set(on ? doubtful.value.map((doubt) => doubt.row.row) : [])
}

async function submit() {
  if (!file.value || !preview.value) return
  const chosen = preview.value.mapping ?? undefined
  failure.value = null
  changed.value = false
  try {
    const result = await createImport.mutateAsync({
      id: id.value,
      file: file.value,
      mapping: chosen,
      digest: preview.value.digest,
      include: [...selected.value],
      keepMapping: !!chosen && keep.value,
    })
    file.value = null
    notify.success(t('import.done', result.inserted))
    await navigateTo(localePath(`/accounts/${id.value}`))
  } catch (error) {
    if (error instanceof ApiError && error.code === 'preview_changed') {
      await load(chosen)
      changed.value = true
    } else {
      failure.value = error
    }
  }
}

// A reload loses the chosen file, so the browser asks first.
function beforeUnload(event: BeforeUnloadEvent) {
  if (file.value) event.preventDefault()
}
onMounted(() => window.addEventListener('beforeunload', beforeUnload))
onUnmounted(() => window.removeEventListener('beforeunload', beforeUnload))
</script>

<template>
  <ViewFrame
    :title="account ? t('import.titleFor', { name: account.name }) : t('import.title')"
    :status="status"
    :error="query.error.value"
    :empty-title="t(account ? 'import.notAllowed.title' : 'account.notFound.title')"
    :empty-text="t(account ? 'import.notAllowed.text' : 'account.notFound.text')"
    @retry="query.refetch()"
  >
    <template #back>
      <p>
        <NuxtLink
          :to="localePath(account ? `/accounts/${account.id}` : '/')"
          class="inline-flex min-h-6 items-center gap-1.5 text-sm underline-offset-4 hover:underline max-md:min-h-11"
        >
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ account ? t('import.back', { name: account.name }) : t('account.back') }}
        </NuxtLink>
      </p>
    </template>
    <template #empty-action>
      <UiButton as-child variant="outline">
        <NuxtLink :to="localePath('/')">{{ t('account.back') }}</NuxtLink>
      </UiButton>
    </template>

    <div v-if="account" class="flex max-w-3xl flex-col gap-6">
      <FileField
        :label="t('import.file.label')"
        :hint="t('import.file.hint')"
        :error="fileError"
        accept=".csv,.xml,text/csv,text/xml,application/xml"
        @select="choose"
      />

      <p v-if="previewImport.isLoading.value" role="status" class="text-sm text-muted-foreground">
        {{ t('import.reading') }}
      </p>
      <UiAlert v-if="failure" variant="destructive" role="alert">
        <CircleAlert />
        <UiAlertDescription>{{ textOf(failure) }}</UiAlertDescription>
      </UiAlert>
      <UiAlert v-if="changed" role="alert">
        <CircleAlert />
        <UiAlertDescription>{{ t('import.changed') }}</UiAlertDescription>
      </UiAlert>

      <template v-if="preview">
        <UiCard v-if="preview.mapping">
          <UiCardHeader>
            <h2 class="leading-none font-semibold">{{ t('import.mapping.title') }}</h2>
            <UiCardDescription>{{ t('import.mapping.text') }}</UiCardDescription>
          </UiCardHeader>
          <UiCardContent class="flex flex-col items-start gap-4">
            <CsvMappingFields v-model="mapping" class="w-full" :columns="preview.columns" />
            <p v-if="!preview.mapping_complete" class="text-sm text-destructive">
              {{ t('import.mapping.incomplete') }}
            </p>
            <p v-if="edited" role="status" class="text-sm">{{ t('import.mapping.edited') }}</p>
            <UiButton variant="outline" class="max-md:h-11" :disabled="busy || !edited" @click="update">
              {{ t('import.mapping.update') }}
            </UiButton>
          </UiCardContent>
        </UiCard>

        <template v-if="preview.mapping_complete">
          <section aria-labelledby="import-preview" class="flex flex-col gap-3">
            <h2 id="import-preview" class="font-semibold">{{ t('import.preview.title') }}</h2>
            <ul class="flex flex-wrap gap-x-6 gap-y-1 text-sm">
              <li>{{ t('import.preview.new', { count: preview.counts.new }) }}</li>
              <li>{{ t('import.preview.known', { count: preview.counts.known }) }}</li>
              <li>{{ t('import.preview.doubtful', { count: preview.counts.doubtful }) }}</li>
              <li>{{ t('import.preview.unreadable', { count: preview.counts.unreadable }) }}</li>
            </ul>
            <p v-if="preview.counts.new === 0" class="text-sm text-muted-foreground">
              {{ t('import.preview.nothing') }}
            </p>
            <template v-else>
              <h3 class="text-sm font-medium">{{ t('import.preview.sample') }}</h3>
              <ul class="divide-y overflow-hidden rounded-lg border bg-card">
                <li
                  v-for="row in preview.sample"
                  :key="row.row"
                  class="flex justify-between gap-4 p-3 text-sm"
                >
                  <div class="flex min-w-0 flex-col">
                    <p class="font-medium break-words">
                      {{ row.counterparty_name || t('transactions.noCounterparty') }}
                    </p>
                    <p v-if="row.purpose" class="break-words text-muted-foreground">{{ row.purpose }}</p>
                    <p class="text-xs text-muted-foreground">{{ day(row.booking_date) }}</p>
                  </div>
                  <p class="shrink-0 font-semibold tabular-nums">
                    {{ signedMoney(row.amount, row.currency) }}
                  </p>
                </li>
              </ul>
            </template>
          </section>

          <section v-if="doubtful.length > 0" aria-labelledby="import-doubts" class="flex flex-col gap-3">
            <h2 id="import-doubts" class="font-semibold">{{ t('import.doubt.title') }}</h2>
            <p class="text-sm text-muted-foreground">{{ t('import.doubt.text') }}</p>
            <div class="flex min-h-6 items-center gap-2 max-md:min-h-11">
              <UiCheckbox
                id="import-all"
                :model-value="allSelected"
                @update:model-value="selectAll($event === true)"
              />
              <label for="import-all" class="text-sm">{{ t('import.doubt.all') }}</label>
            </div>
            <ul class="divide-y overflow-hidden rounded-lg border bg-card">
              <li
                v-for="doubt in doubtful.slice(0, shown)"
                :key="doubt.row.row"
                class="flex flex-col gap-2 p-3"
              >
                <div class="flex min-h-6 items-center gap-2 max-md:min-h-11">
                  <UiCheckbox
                    :id="`import-row-${doubt.row.row}`"
                    :model-value="selected.has(doubt.row.row)"
                    @update:model-value="select(doubt.row.row, $event === true)"
                  />
                  <label :for="`import-row-${doubt.row.row}`" class="text-sm font-medium">
                    {{ t('import.doubt.select', { row: doubt.row.row }) }}
                  </label>
                </div>
                <div class="grid gap-3 text-sm sm:grid-cols-2">
                  <div
                    v-for="side in [
                      { title: t('import.doubt.file'), entry: doubt.row },
                      { title: t(`transactionSource.${doubt.stored.source}`), entry: doubt.stored },
                    ]"
                    :key="side.title"
                    class="min-w-0"
                  >
                    <p class="text-xs text-muted-foreground">{{ side.title }}</p>
                    <p class="font-semibold tabular-nums">
                      {{ money(side.entry.amount, side.entry.currency) }}
                    </p>
                    <p>{{ day(side.entry.booking_date) }}</p>
                    <p class="break-words">
                      {{ side.entry.counterparty_name || t('transactions.noCounterparty') }}
                    </p>
                    <p class="break-words text-muted-foreground">{{ side.entry.purpose }}</p>
                  </div>
                </div>
              </li>
            </ul>
            <UiButton
              v-if="shown < doubtful.length"
              variant="outline"
              class="self-center max-md:h-11"
              @click="shown += step"
            >
              {{ t('import.doubt.more') }}
            </UiButton>
          </section>
        </template>

        <section
          v-if="preview.unreadable.length > 0"
          aria-labelledby="import-unreadable"
          class="flex flex-col gap-2"
        >
          <h2 id="import-unreadable" class="font-semibold">{{ t('import.unreadable.title') }}</h2>
          <p class="text-sm text-muted-foreground">{{ t('import.unreadable.text') }}</p>
          <ul class="text-sm">
            <li v-for="row in preview.unreadable" :key="row.line">
              {{
                row.field === 'quote'
                  ? t('import.unreadable.quote', { line: row.line })
                  : t('import.unreadable.line', { line: row.line, field: t(`import.field.${row.field}`) })
              }}
            </li>
          </ul>
        </section>

        <div v-if="preview.mapping_complete" class="flex flex-col items-start gap-3">
          <div v-if="preview.mapping" class="flex min-h-6 items-center gap-2 max-md:min-h-11">
            <UiCheckbox id="import-keep" :model-value="keep" @update:model-value="keep = $event === true" />
            <label for="import-keep" class="text-sm">{{ t('import.mapping.keep') }}</label>
          </div>
          <UiButton class="max-md:h-11" :disabled="busy || edited || count === 0" @click="submit">
            {{ t('import.submit', count) }}
          </UiButton>
        </div>
      </template>
    </div>
  </ViewFrame>
</template>

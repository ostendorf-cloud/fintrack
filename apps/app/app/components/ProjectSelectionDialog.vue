<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas, Transaction } from '@cashflut/api-client'
import { parts, sumResults, type SelectionReport } from '~/utils/project'

// Adds the selected transactions to a project, or takes them out of one. A large selection goes in
// parts, and a second try after a failure sends only the parts that are not stored. Whatever is stored
// is reported when the dialog closes.
const props = defineProps<{ action: 'add' | 'remove'; transactions: Transaction[] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ done: [reports: SelectionReport[]]; closeAutoFocus: [event: Event] }>()
const { t } = useI18n()
const session = useSessionStore()
const query = useProjectsQuery()
const { changeProjectSelection } = useMutations()

interface Target {
  id: string
  name: string
  /** The name in the choice, with the household in front of one of its projects. */
  label: string
}
/** A save into one project: what is still to send and what is stored. */
interface Run {
  action: 'add' | 'remove'
  project: Target
  waiting: string[][]
  results: Schemas['ProjectSelectionResult'][]
}

const chosen = ref('')
const error = ref('')
const failure = ref<unknown>(null)
const run = shallowRef<Run | null>(null)
/** The saves into other projects before this one. */
let earlier: Run[] = []
let saving = false

// Taking out offers only the projects that hold one of the transactions. The project of a save stays:
// a retry needs it, also when it is closed by now or holds none of the rest.
const projects = computed<Target[]>(() => {
  const offered = (query.data.value?.items ?? [])
    .filter(
      (project) =>
        project.closed_at === null &&
        (props.action === 'add' || props.transactions.some((row) => row.project_ids.includes(project.id))),
    )
    .map((project) => ({
      id: project.id,
      name: project.name,
      label:
        project.space_id === session.household?.id
          ? `${session.household.name}: ${project.name}`
          : project.name,
    }))
  const kept = run.value?.project
  return kept && !offered.some((project) => project.id === kept.id) ? [...offered, kept] : offered
})

function report() {
  const reports = [...earlier, ...(run.value ? [run.value] : [])]
    .filter((item) => item.results.length > 0)
    .map((item) => ({ action: item.action, project: item.project.name, result: sumResults(item.results) }))
  earlier = []
  run.value = null
  if (reports.length > 0) emit('done', reports)
}
watch(open, (value) => {
  // While a save runs, it reports when it ends, and a dialog that is opened again shows it.
  if (saving) return
  if (!value) return report()
  chosen.value = ''
  error.value = ''
  failure.value = null
  earlier = []
  run.value = null
})

const options = computed(() => [
  { value: '', label: t('projects.selection.choose') },
  ...projects.value.map((project) => ({ value: project.id, label: project.label })),
])

async function save() {
  if (saving) return
  const project = projects.value.find((item) => item.id === chosen.value)
  error.value = project ? '' : messageKey('projects.error.project')
  failure.value = null
  if (!project) return
  let current = run.value
  if (current?.project.id !== project.id) {
    // Another project starts again with the whole selection.
    if (current) earlier.push(current)
    const waiting = parts(props.transactions.map((row) => row.id))
    current = { action: props.action, project, waiting, results: [] }
    run.value = current
  }
  let stored = false
  saving = true
  try {
    while (current.waiting.length > 0) {
      const ids = current.waiting[0]!
      current.results.push(
        await changeProjectSelection.mutateAsync({ id: project.id, action: current.action, ids }),
      )
      current.waiting = current.waiting.slice(1)
    }
    stored = true
    open.value = false
  } catch (caught) {
    failure.value = caught
  } finally {
    saving = false
  }
  if (stored || !open.value) report()
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t(`projects.selection.${action}.title`)"
    :description="t('projects.selection.count', { count: transactions.length }, transactions.length)"
    :submit-label="t(`projects.selection.${action}.submit`)"
    :busy="changeProjectSelection.isLoading.value"
    :failure="failure"
    @submit="save"
    @close-auto-focus="emit('closeAutoFocus', $event)"
  >
    <SelectField
      v-model="chosen"
      :label="t('projects.selection.project')"
      :options="options"
      :error="error || undefined"
    />
  </FormDialog>
</template>

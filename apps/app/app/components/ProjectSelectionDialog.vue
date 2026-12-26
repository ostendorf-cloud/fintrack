<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas, Transaction } from '@cashflut/api-client'
import { parts, sumResults } from '~/utils/project'

// Adds the selected transactions to a project, or takes them out of one. A large selection goes in
// parts, and a second try after a failure sends only the parts that are not stored.
const props = defineProps<{ action: 'add' | 'remove'; transactions: Transaction[] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ done: [result: Schemas['ProjectSelectionResult'], project: string] }>()
const { t } = useI18n()
const session = useSessionStore()
const query = useProjectsQuery()
const { changeProjectSelection } = useMutations()

const chosen = ref('')
const error = ref('')
const failure = ref<unknown>(null)
let waiting: string[][] = []
let results: Schemas['ProjectSelectionResult'][] = []

// Taking out offers only the projects that hold one of the transactions.
const projects = computed(() =>
  (query.data.value?.items ?? []).filter(
    (project) =>
      project.closed_at === null &&
      (props.action === 'add' || props.transactions.some((row) => row.project_ids.includes(project.id))),
  ),
)
watch(open, (value) => {
  if (!value) {
    // Closed after a failure: what is stored already is still reported.
    const project = projects.value.find((item) => item.id === chosen.value)
    if (project && results.length > 0 && waiting.length > 0) emit('done', sumResults(results), project.name)
    return
  }
  chosen.value = ''
  error.value = ''
  failure.value = null
  results = []
  waiting = []
})
// Another project starts again.
watch(chosen, () => {
  results = []
  waiting = []
})

const options = computed(() => [
  { value: '', label: t('projects.selection.choose') },
  ...projects.value.map((project) => ({
    value: project.id,
    label:
      project.space_id === session.household?.id
        ? `${session.household.name}: ${project.name}`
        : project.name,
  })),
])

async function save() {
  const project = projects.value.find((item) => item.id === chosen.value)
  error.value = project ? '' : messageKey('projects.error.project')
  failure.value = null
  if (!project) return
  if (waiting.length === 0 && results.length === 0) waiting = parts(props.transactions.map((row) => row.id))
  try {
    while (waiting.length > 0) {
      results.push(
        await changeProjectSelection.mutateAsync({ id: project.id, action: props.action, ids: waiting[0]! }),
      )
      waiting = waiting.slice(1)
    }
    open.value = false
    emit('done', sumResults(results), project.name)
  } catch (caught) {
    failure.value = caught
  }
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
  >
    <SelectField
      v-model="chosen"
      :label="t('projects.selection.project')"
      :options="options"
      :error="error || undefined"
    />
  </FormDialog>
</template>

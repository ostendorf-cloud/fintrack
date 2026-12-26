<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { emptyProject, projectForm, projectInput, type ProjectErrors } from '~/utils/project'

// Adds a project to one space, or changes one. The space of a project stays.
const props = defineProps<{ spaceId: string; project: Schemas['Project'] | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const notify = useNotify()
const { createProject, updateProject } = useMutations()

const form = ref(emptyProject())
const errors = ref<ProjectErrors>({})
const failure = ref<unknown>(null)

watch(open, (value) => {
  if (!value) return
  form.value = props.project ? projectForm(locale.value, props.project) : emptyProject()
  errors.value = {}
  failure.value = null
})

async function save() {
  const result = projectInput(locale.value, form.value)
  errors.value = result.errors
  failure.value = null
  if (!result.input) return
  try {
    if (props.project) await updateProject.mutateAsync({ id: props.project.id, project: result.input })
    else await createProject.mutateAsync({ ...result.input, space_id: props.spaceId })
    open.value = false
    notify.success(t('projects.dialog.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="project ? t('projects.dialog.editTitle', { name: project.name }) : t('projects.create')"
    :description="t('projects.dialog.text')"
    :submit-label="project ? t('form.save') : t('projects.create')"
    :busy="createProject.isLoading.value || updateProject.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <TextField
      v-model="form.name"
      :label="t('projects.field.name')"
      :error="errors.name"
      :maxlength="100"
      required
    />
    <TextField v-model="form.starts_on" type="date" :label="t('projects.field.startsOn')" />
    <TextField
      v-model="form.ends_on"
      type="date"
      :label="t('projects.field.endsOn')"
      :hint="t('projects.field.periodHint')"
      :error="errors.ends_on"
    />
    <TextField
      v-model="form.amount"
      inputmode="decimal"
      :label="t('projects.field.budget')"
      :hint="t('projects.field.budgetHint')"
      :error="errors.amount"
      :maxlength="30"
    />
    <TextField
      v-if="form.amount.trim()"
      v-model="form.currency"
      :label="t('projects.field.currency')"
      :hint="t('projects.field.currencyHint')"
      :error="errors.currency"
      :maxlength="3"
      required
    />
  </FormDialog>
</template>

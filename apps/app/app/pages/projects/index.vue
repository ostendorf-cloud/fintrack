<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const { spaceId, options: spaces } = useSpaceChoice()
const query = useProjectsQuery()
useHead({ title: () => t('projects.title') })

const shown = computed(() =>
  (query.data.value?.items ?? []).filter((item) => item.space_id === spaceId.value),
)
const open = computed(() => shown.value.filter((item) => item.closed_at === null))
const closed = computed(() => shown.value.filter((item) => item.closed_at !== null))
const status = computed(() => pickViewStatus(query.status.value, shown.value.length))

const dialogOpen = ref(false)
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="t('projects.title')"
    :description="t('projects.description')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('projects.empty.title')"
    :empty-text="t('projects.empty.text')"
    @retry="query.refetch()"
  >
    <template #actions>
      <UiButton class="max-md:h-11" @click="dialogOpen = true">{{ t('projects.create') }}</UiButton>
    </template>
    <template v-if="spaces.length > 1" #filters>
      <SelectField v-model="spaceId" class="max-w-xs" :label="t('projects.space')" :options="spaces" />
    </template>
    <template #empty-action>
      <UiButton class="max-md:h-11" @click="dialogOpen = true">{{ t('projects.create') }}</UiButton>
    </template>

    <section v-if="open.length > 0" class="flex flex-col gap-3">
      <h2 class="font-semibold">{{ t('projects.open') }}</h2>
      <ul class="divide-y rounded-lg border bg-card">
        <ProjectItem v-for="project in open" :key="project.id" :project="project" />
      </ul>
    </section>
    <section v-if="closed.length > 0" class="flex flex-col gap-3">
      <h2 class="font-semibold">{{ t('projects.closedList') }}</h2>
      <ul class="divide-y rounded-lg border bg-card">
        <ProjectItem v-for="project in closed" :key="project.id" :project="project" />
      </ul>
    </section>

    <template #dialogs>
      <ProjectDialog v-model:open="dialogOpen" :space-id="spaceId" :project="null" />
    </template>
  </ViewFrame>
</template>

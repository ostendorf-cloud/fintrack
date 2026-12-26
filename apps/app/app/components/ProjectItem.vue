<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

// One project in a list, with a link to its page.
defineProps<{ project: Schemas['Project'] }>()
const { t } = useI18n()
const localePath = useLocalePath()
const nameId = useId()
</script>

<template>
  <li class="flex flex-col gap-2 p-4" :aria-labelledby="nameId">
    <div class="flex flex-wrap items-baseline justify-between gap-x-4">
      <h3 :id="nameId" class="min-w-0 font-medium break-words">
        <NuxtLink
          :to="localePath(`/projects/${project.id}`)"
          class="inline-flex min-h-6 items-center underline underline-offset-4 max-md:min-h-11"
        >
          {{ project.name }}
        </NuxtLink>
      </h3>
      <UiBadge v-if="project.closed_at" variant="secondary">{{ t('projects.closed') }}</UiBadge>
    </div>
    <ProjectFigures :project="project" />
  </li>
</template>

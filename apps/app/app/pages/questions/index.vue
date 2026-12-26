<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A new question and the earlier conversations.
const { t } = useI18n()
const localePath = useLocalePath()
const router = useRouter()
const notify = useNotify()
const { dateTime } = useFormat()
const { blocked } = useQuestionAccess()
const { createConversation } = useMutations()
const query = useConversationsQuery()
useHead({ title: () => t('questions.title') })

const items = computed(() => query.data.value?.items ?? [])
const status = computed(() => pickViewStatus(query.status.value, items.value.length))
const text = ref('')

async function ask(question: string) {
  try {
    const conversation = await createConversation.mutateAsync(question)
    text.value = ''
    await router.push(localePath(`/questions/${conversation.id}`))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="t('questions.title')"
    :description="t('questions.description')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('questions.empty.title')"
    :empty-text="t('questions.empty.text')"
    @retry="query.refetch()"
  >
    <template #banner>
      <QuestionNotices />
    </template>
    <template #filters>
      <QuestionForm
        v-model="text"
        :label="t('questions.field')"
        :hint="t('questions.example')"
        :busy="createConversation.isLoading.value"
        :disabled="blocked"
        @ask="ask"
      />
    </template>

    <section class="flex min-w-0 flex-col gap-3" aria-labelledby="conversations">
      <h2 id="conversations" class="font-semibold">{{ t('questions.earlier') }}</h2>
      <ul class="divide-y rounded-lg border bg-card">
        <li v-for="item in items" :key="item.id">
          <NuxtLink
            :to="localePath(`/questions/${item.id}`)"
            class="flex min-h-11 flex-col gap-1 p-3 hover:bg-muted"
          >
            <span class="break-words">{{ item.title }}</span>
            <span class="text-sm text-muted-foreground">{{ dateTime(item.updated_at) }}</span>
          </NuxtLink>
        </li>
      </ul>
    </section>
  </ViewFrame>
</template>

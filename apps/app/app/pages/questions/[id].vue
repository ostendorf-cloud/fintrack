<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A conversation: its questions with their answers and the queries behind them.
import { ArrowLeft } from '@lucide/vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const notify = useNotify()
const { blocked } = useQuestionAccess()
const { askQuestion, deleteConversation } = useMutations()

const id = computed(() => String(route.params.id))
const query = useConversationQuery(id)
const questions = computed(() => query.data.value?.questions ?? [])
const status = computed(() => {
  if (isNotFound(query.error.value)) return 'empty'
  return pickViewStatus(query.status.value, questions.value.length)
})
useHead({ title: () => questions.value[0]?.question ?? t('questions.title') })

const running = computed(() => isRunning(questions.value))
let timer: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  timer = setInterval(() => {
    if (running.value) void query.refetch()
  }, questionRefresh)
})
onUnmounted(() => clearInterval(timer))

/** The view of an answer names its categories as the query counted them. */
const viewOf = (question: ConversationQuestion): StatisticsView =>
  question.queries.some((item) => item.view === 'household') ? 'household' : 'person'

const text = ref('')
async function ask(question: string) {
  try {
    await askQuestion.mutateAsync({ id: id.value, question })
    text.value = ''
  } catch (error) {
    notify.failure(error)
  }
}

const deleteOpen = ref(false)
async function remove() {
  try {
    await deleteConversation.mutateAsync(id.value)
    notify.success(t('questions.delete.done'))
    await router.push(localePath('/questions'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="t('questions.conversation')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('questions.gone.title')"
    :empty-text="t('questions.gone.text')"
    @retry="query.refetch()"
  >
    <template #back>
      <p>
        <NuxtLink
          :to="localePath('/questions')"
          class="inline-flex min-h-6 items-center gap-1.5 text-sm underline-offset-4 hover:underline max-md:min-h-11"
        >
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('questions.back') }}
        </NuxtLink>
      </p>
    </template>
    <template v-if="status === 'content'" #actions>
      <UiButton variant="outline" class="max-md:h-11" @click="deleteOpen = true">
        {{ t('questions.delete.action') }}
      </UiButton>
    </template>
    <template #banner>
      <QuestionNotices />
    </template>

    <article v-for="question in questions" :key="question.id" class="flex min-w-0 flex-col gap-3">
      <h2 class="font-semibold break-words">{{ question.question }}</h2>
      <p v-if="question.state === 'running'" role="status" class="text-muted-foreground">
        {{ t('questions.running') }}
      </p>
      <UiAlert v-else-if="question.state === 'failed'" variant="destructive" role="alert">
        <UiAlertDescription>{{ t(failureKey(question.error_code)) }}</UiAlertDescription>
      </UiAlert>
      <QuestionAnswer v-else-if="question.answer" :parts="question.answer" :view="viewOf(question)" />
      <p v-else>{{ t('questions.tablesOnly') }}</p>
      <QueryResult v-for="(item, index) in question.queries" :key="index" :query="item" />
    </article>

    <QuestionForm
      v-model="text"
      :label="t('questions.next')"
      :busy="askQuestion.isLoading.value || running"
      :disabled="blocked"
      @ask="ask"
    />

    <template #empty-action>
      <UiButton class="max-md:h-11" as-child>
        <NuxtLink :to="localePath('/questions')">{{ t('questions.gone.action') }}</NuxtLink>
      </UiButton>
    </template>
    <template #dialogs>
      <ConfirmDialog
        v-model:open="deleteOpen"
        :title="t('questions.delete.title', { name: questions[0]?.question ?? '' })"
        :description="t('questions.delete.text')"
        :confirm-label="t('questions.delete.confirm')"
        @confirm="remove"
      />
    </template>
  </ViewFrame>
</template>

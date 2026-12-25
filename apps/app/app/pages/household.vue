<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Invitation } from '@fintrack/api-client'

const { t } = useI18n()
const session = useSessionStore()
const notify = useNotify()
const { dateTime } = useFormat()
const { createHousehold, renameHousehold, leaveHousehold, invite, withdrawInvitation } = useMutations()
useHead({ title: () => t('household.title') })

const household = useHouseholdQuery()
const invitations = useInvitationsQuery()
const received = useReceivedInvitationsQuery()

const data = computed(() => (session.household ? household.data.value : undefined))
const status = computed<ViewStatus>(() => {
  if (!session.household) return 'empty'
  return pickViewStatus(household.status.value, data.value ? 1 : 0)
})
const invitationRows = computed(() => invitations.data.value?.items ?? [])
const invitationStatus = computed(() => pickViewStatus(invitations.status.value, invitationRows.value.length))

// One dialog creates and renames.
const nameOpen = ref(false)
const name = ref('')
const nameError = ref<string>()
const nameFailure = ref<unknown>(null)

function openName() {
  name.value = session.household?.name ?? ''
  nameError.value = undefined
  nameFailure.value = null
  nameOpen.value = true
}

async function saveName() {
  const value = name.value.trim()
  nameError.value = value ? undefined : messageKey('form.required')
  if (!value) return
  nameFailure.value = null
  const id = session.household?.id
  try {
    if (id) await renameHousehold.mutateAsync({ id, name: value })
    else await createHousehold.mutateAsync(value)
    nameOpen.value = false
    notify.success(t(id ? 'household.rename.saved' : 'household.create.saved'))
  } catch (error) {
    nameFailure.value = error
  }
}

const email = ref('')
const emailError = ref<string>()
const sent = ref('')

async function sendInvitation() {
  const value = email.value.trim()
  sent.value = ''
  emailError.value = /^[^\s@]+@[^\s@]+$/.test(value) ? undefined : messageKey('household.invite.invalid')
  if (emailError.value || !session.household) return
  try {
    await invite.mutateAsync({ id: session.household.id, email: value })
    sent.value = value
    email.value = ''
  } catch (error) {
    notify.failure(error)
  }
}

const withdrawOpen = ref(false)
const withdrawing = ref<Invitation | null>(null)
function askWithdraw(invitation: Invitation) {
  withdrawing.value = invitation
  withdrawOpen.value = true
}
async function withdraw() {
  if (!session.household || !withdrawing.value) return
  try {
    await withdrawInvitation.mutateAsync({
      id: session.household.id,
      invitationId: withdrawing.value.id,
    })
    notify.success(t('household.invitations.withdrawn'))
  } catch (error) {
    notify.failure(error)
  }
}

const leaveOpen = ref(false)
const last = computed(() => data.value?.members.length === 1)
async function leave() {
  if (!session.household) return
  try {
    await leaveHousehold.mutateAsync(session.household.id)
    notify.success(t('household.leave.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="t('household.title')"
    :description="t('household.description')"
    :status="status"
    :error="session.household ? household.error.value : null"
    :empty-title="t('household.empty.title')"
    :empty-text="t('household.empty.text')"
    @retry="household.refetch()"
  >
    <template #banner>
      <UiAlert v-if="received.error.value" variant="destructive" role="alert">
        <UiAlertDescription>
          <p>{{ t('household.received.failed') }}</p>
          <UiButton variant="outline" size="sm" class="mt-3" @click="received.refetch()">
            {{ t('states.error.retry') }}
          </UiButton>
        </UiAlertDescription>
      </UiAlert>
      <ReceivedInvitations :items="received.data.value?.items ?? []" />
    </template>
    <template #empty-action>
      <UiButton class="max-md:h-11" @click="openName">{{ t('household.create.action') }}</UiButton>
    </template>

    <div v-if="data" class="flex flex-col gap-6">
      <UiCard>
        <UiCardHeader>
          <h2 class="leading-none font-semibold break-words">{{ data.name }}</h2>
          <UiCardDescription>{{ t('household.members.text') }}</UiCardDescription>
        </UiCardHeader>
        <UiCardContent class="flex flex-col gap-4">
          <ul class="divide-y rounded-md border" :aria-label="t('household.members.label')">
            <li v-for="member in data.members" :key="member.user_id" class="p-3">
              <p class="font-medium break-words">
                {{ member.name || member.email }}
                <span v-if="member.user_id === session.me?.id" class="font-normal text-muted-foreground">
                  {{ t('household.members.you') }}
                </span>
              </p>
              <p class="text-sm break-all text-muted-foreground">{{ member.email }}</p>
            </li>
          </ul>
          <div>
            <UiButton variant="outline" class="max-md:h-11" @click="openName">
              {{ t('household.rename.action') }}
            </UiButton>
          </div>
        </UiCardContent>
      </UiCard>

      <UiCard>
        <UiCardHeader>
          <h2 class="leading-none font-semibold">{{ t('household.invite.title') }}</h2>
          <UiCardDescription>{{ t('household.invite.text') }}</UiCardDescription>
        </UiCardHeader>
        <UiCardContent class="flex flex-col gap-3">
          <form novalidate class="flex flex-col items-start gap-3" @submit.prevent="sendInvitation">
            <TextField
              v-model="email"
              type="email"
              inputmode="email"
              :label="t('household.invite.field')"
              :error="emailError"
              :maxlength="254"
              required
            />
            <UiButton type="submit" class="max-md:h-11" :disabled="invite.isLoading.value">
              {{ t('household.invite.action') }}
            </UiButton>
          </form>
          <p role="status" class="text-sm break-words">
            {{ sent ? t('household.invite.sent', { email: sent }) : '' }}
          </p>
        </UiCardContent>
      </UiCard>

      <section aria-labelledby="invitations-title" class="flex flex-col gap-3">
        <h2 id="invitations-title" class="font-semibold">{{ t('household.invitations.title') }}</h2>
        <UiSkeleton v-if="invitationStatus === 'loading'" class="h-16" />
        <UiAlert v-if="invitations.error.value" variant="destructive" role="alert">
          <UiAlertDescription>
            <p>{{ t('household.invitations.failed') }}</p>
            <UiButton variant="outline" size="sm" class="mt-3" @click="invitations.refetch()">
              {{ t('states.error.retry') }}
            </UiButton>
          </UiAlertDescription>
        </UiAlert>
        <p v-if="invitationStatus === 'empty'" class="text-sm text-muted-foreground">
          {{ t('household.invitations.empty') }}
        </p>
        <ul v-if="invitationStatus === 'content'" class="divide-y rounded-lg border bg-card">
          <li
            v-for="item in invitationRows"
            :key="item.id"
            class="flex flex-wrap items-center justify-between gap-3 p-4"
          >
            <div class="min-w-0">
              <p class="font-medium break-all">{{ item.email }}</p>
              <p class="text-sm text-muted-foreground">
                {{ t(`invitationState.${item.state}`) }}
                <template v-if="item.state === 'open'">
                  · {{ t('household.invitations.until', { time: dateTime(item.expires_at) }) }}
                </template>
              </p>
            </div>
            <UiButton
              v-if="item.state === 'open'"
              variant="outline"
              class="max-md:h-11"
              @click="askWithdraw(item)"
            >
              {{ t('household.invitations.withdraw') }}
              <span class="sr-only">{{ item.email }}</span>
            </UiButton>
          </li>
        </ul>
      </section>

      <section aria-labelledby="leave-title" class="flex flex-col gap-2">
        <h2 id="leave-title" class="font-semibold">{{ t('household.leave.title') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('household.leave.text') }}</p>
        <div>
          <UiButton variant="destructive" class="max-md:h-11" @click="leaveOpen = true">
            {{ t('household.leave.action') }}
          </UiButton>
        </div>
      </section>
    </div>

    <template #dialogs>
      <FormDialog
        v-model:open="nameOpen"
        :title="session.household ? t('household.rename.action') : t('household.create.action')"
        :description="t('household.create.description')"
        :submit-label="session.household ? t('form.save') : t('household.create.action')"
        :busy="createHousehold.isLoading.value || renameHousehold.isLoading.value"
        :failure="nameFailure"
        @submit="saveName"
      >
        <TextField
          v-model="name"
          :label="t('household.create.field')"
          :error="nameError"
          :maxlength="100"
          required
        />
      </FormDialog>
      <ConfirmDialog
        v-model:open="withdrawOpen"
        :title="t('household.invitations.confirmTitle', { email: withdrawing?.email ?? '' })"
        :description="t('household.invitations.confirmText')"
        :confirm-label="t('household.invitations.withdraw')"
        @confirm="withdraw"
      />
      <ConfirmDialog
        v-model:open="leaveOpen"
        :title="t('household.leave.confirmTitle', { name: data?.name ?? '' })"
        :description="last ? t('household.leave.confirmLast') : t('household.leave.confirmText')"
        :confirm-label="t('household.leave.action')"
        @confirm="leave"
      />
    </template>
  </ViewFrame>
</template>

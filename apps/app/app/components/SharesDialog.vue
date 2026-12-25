<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Account, Person } from '@fintrack/api-client'

// The shares of a household account: one field for each member, with the sum and what is left.
const props = defineProps<{ account: Account; householdId: string; members: Person[] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const { percent } = useFormat()
const notify = useNotify()
const { assignAccount } = useMutations()

const inputs = ref<Record<string, string>>({})
const failure = ref<unknown>(null)

// The fields start with what is set each time the dialog opens. A live update does not touch them.
watch(open, (value) => {
  if (!value) return
  failure.value = null
  inputs.value = Object.fromEntries(
    props.members.map((member) => {
      const share = props.account.shares.find((item) => item.user_id === member.user_id)
      return [member.user_id, percentString(parsePercent(share?.percent ?? '0') ?? 0)]
    }),
  )
})

const check = computed(() => checkShares(inputs.value))
const total = computed(() => percent(percentString(check.value.total)))
const rest = computed(() => percent(percentString(Math.max(whole - check.value.total, 0))))

async function save() {
  const { shares } = check.value
  if (!shares) return
  failure.value = null
  try {
    await assignAccount.mutateAsync({
      id: props.account.id,
      assignment: { household_id: props.householdId, shares },
    })
    open.value = false
    notify.success(t('account.shares.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('account.shares.title', { name: account.name })"
    :description="t('account.shares.description')"
    :submit-label="t('account.shares.save')"
    :busy="assignAccount.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <TextField
      v-for="member in members"
      :key="member.user_id"
      :model-value="inputs[member.user_id] ?? ''"
      :label="t('account.shares.field', { name: member.name || member.email })"
      inputmode="decimal"
      :maxlength="6"
      :error="check.invalid.includes(member.user_id) ? messageKey('account.shares.invalid') : undefined"
      @update:model-value="inputs[member.user_id] = $event"
    />
    <p role="status" class="text-sm" :class="check.exceeds ? 'text-destructive' : 'text-muted-foreground'">
      {{
        check.exceeds ? t('account.shares.exceeds', { total }) : t('account.shares.total', { total, rest })
      }}
    </p>
  </FormDialog>
</template>

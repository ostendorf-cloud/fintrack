<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A new version waits for the person: a message that stays, with a button. It takes no focus and
// moves nothing on the page.
import { toast } from 'vue-sonner'

const { t, locale } = useI18n()
const ready = useState('update-ready', () => false)

function show() {
  if (!ready.value) return
  toast(t('update.text'), {
    id: 'update-ready',
    duration: Number.POSITIVE_INFINITY,
    action: { label: t('update.reload'), onClick: () => window.location.reload() },
  })
}

// After the mount, so that the toaster of the layout listens.
onMounted(() => {
  show()
  watch([ready, locale], () => nextTick(show))
})
</script>

<template>
  <span hidden />
</template>

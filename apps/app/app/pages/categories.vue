<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Category, Schemas } from '@cashflut/api-client'

const { t } = useI18n()
const notify = useNotify()
const { query, items, label, path, inSpace, options } = useCategories()
const { spaceId, options: spaces } = useSpaceChoice()
const { createCategory, renameCategory, deleteCategory } = useMutations()
useHead({ title: () => t('categories.title') })

const tree = computed(() => categoryTree(inSpace(spaceId.value)))
const status = computed(() => pickViewStatus(query.status.value, tree.value.length))

// One dialog adds a main category and a subcategory.
const createOpen = ref(false)
const parent = ref<Category | null>(null)
const kind = ref<'income' | 'spending' | 'saving'>('spending')
const name = ref('')
const nameError = ref<string>()
const failure = ref<unknown>(null)
const kinds = computed(() => [
  { value: 'spending', label: t('categoryKind.spending') },
  { value: 'income', label: t('categoryKind.income') },
  { value: 'saving', label: t('categoryKind.saving') },
])

function clear(value: string) {
  name.value = value
  nameError.value = undefined
  failure.value = null
}

function startCreate(main: Category | null) {
  parent.value = main
  kind.value = 'spending'
  clear('')
  createOpen.value = true
}

async function create() {
  const value = name.value.trim()
  nameError.value = value ? undefined : messageKey('form.required')
  if (!value) return
  failure.value = null
  const input: Schemas['CategoryInput'] = parent.value
    ? { space_id: spaceId.value, parent_id: parent.value.id, name: value }
    : { space_id: spaceId.value, kind: kind.value, name: value }
  try {
    await createCategory.mutateAsync(input)
    createOpen.value = false
    notify.success(t('categories.create.saved'))
  } catch (error) {
    failure.value = error
  }
}

const renameOpen = ref(false)
const renaming = ref<Category | null>(null)

function startRename(category: Category) {
  renaming.value = category
  clear(label(category))
  renameOpen.value = true
}

async function saveName(value: string | null) {
  if (!renaming.value) return
  failure.value = null
  try {
    await renameCategory.mutateAsync({ id: renaming.value.id, name: value })
    renameOpen.value = false
    notify.success(t('categories.rename.saved'))
  } catch (error) {
    failure.value = error
  }
}

async function rename() {
  const value = name.value.trim()
  nameError.value = value ? undefined : messageKey('form.required')
  if (!value || !renaming.value) return
  // An unchanged translated name stays translated.
  if (value === label(renaming.value)) {
    renameOpen.value = false
    return
  }
  await saveName(value)
}

const deleteOpen = ref(false)
const deleting = ref<Category | null>(null)
const replacement = ref('')
const gone = computed(() =>
  items.value
    .filter((item) => item.id === deleting.value?.id || item.parent_id === deleting.value?.id)
    .map((item) => item.id),
)
const replacements = computed(() => [
  { value: '', label: t('categories.delete.none') },
  ...options(spaceId.value).filter((option) => !gone.value.includes(option.value)),
])
const deleteText = computed(() =>
  gone.value.length > 1 ? t('categories.delete.textWithChildren') : t('categories.delete.text'),
)

function startDelete(category: Category) {
  deleting.value = category
  replacement.value = ''
  failure.value = null
  deleteOpen.value = true
}

async function remove() {
  if (!deleting.value) return
  failure.value = null
  try {
    await deleteCategory.mutateAsync({
      id: deleting.value.id,
      replacementId: replacement.value || undefined,
    })
    deleteOpen.value = false
    notify.success(t('categories.delete.done'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="t('categories.title')"
    :description="t('categories.description')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('categories.empty.title')"
    :empty-text="t('categories.empty.text')"
    @retry="query.refetch()"
  >
    <template #actions>
      <UiButton class="max-md:h-11" @click="startCreate(null)">{{ t('categories.create.action') }}</UiButton>
    </template>
    <template v-if="spaces.length > 1" #filters>
      <SelectField v-model="spaceId" class="max-w-xs" :label="t('categories.space')" :options="spaces" />
    </template>
    <template #empty-action>
      <UiButton class="max-md:h-11" @click="startCreate(null)">{{ t('categories.create.action') }}</UiButton>
    </template>

    <ul class="flex flex-col gap-4">
      <li v-for="node in tree" :key="node.category.id" class="rounded-lg border bg-card">
        <div class="flex flex-wrap items-center justify-between gap-3 p-4">
          <div class="min-w-0">
            <h2 class="font-semibold break-words">{{ label(node.category) }}</h2>
            <p class="text-sm text-muted-foreground">{{ t(`categoryKind.${node.category.kind}`) }}</p>
          </div>
          <div class="flex flex-wrap gap-2">
            <UiButton
              v-if="!isFixed(node.category)"
              variant="outline"
              size="sm"
              class="max-md:h-11"
              @click="startCreate(node.category)"
            >
              {{ t('categories.create.sub') }}
              <span class="sr-only">{{ label(node.category) }}</span>
            </UiButton>
            <UiButton variant="outline" size="sm" class="max-md:h-11" @click="startRename(node.category)">
              {{ t('categories.rename.action') }}
              <span class="sr-only">{{ label(node.category) }}</span>
            </UiButton>
            <UiButton
              v-if="!isFixed(node.category)"
              variant="outline"
              size="sm"
              class="max-md:h-11"
              @click="startDelete(node.category)"
            >
              {{ t('categories.delete.action') }}
              <span class="sr-only">{{ label(node.category) }}</span>
            </UiButton>
          </div>
        </div>
        <ul v-if="node.children.length > 0" class="divide-y border-t">
          <li
            v-for="child in node.children"
            :key="child.id"
            class="flex flex-wrap items-center justify-between gap-3 py-3 pr-4 pl-8"
          >
            <span class="min-w-0 break-words">{{ label(child) }}</span>
            <div class="flex flex-wrap gap-2">
              <UiButton variant="ghost" size="sm" class="max-md:h-11" @click="startRename(child)">
                {{ t('categories.rename.action') }}
                <span class="sr-only">{{ label(child) }}</span>
              </UiButton>
              <UiButton variant="ghost" size="sm" class="max-md:h-11" @click="startDelete(child)">
                {{ t('categories.delete.action') }}
                <span class="sr-only">{{ label(child) }}</span>
              </UiButton>
            </div>
          </li>
        </ul>
      </li>
    </ul>

    <template #dialogs>
      <FormDialog
        v-model:open="createOpen"
        :title="
          parent ? t('categories.create.subTitle', { name: label(parent) }) : t('categories.create.action')
        "
        :description="parent ? t('categories.create.subText') : t('categories.create.text')"
        :submit-label="t('categories.create.action')"
        :busy="createCategory.isLoading.value"
        :failure="failure"
        @submit="create"
      >
        <TextField
          v-model="name"
          :label="t('categories.name')"
          :error="nameError"
          :maxlength="100"
          required
        />
        <SelectField v-if="!parent" v-model="kind" :label="t('categories.kind')" :options="kinds" />
      </FormDialog>
      <FormDialog
        v-model:open="renameOpen"
        :title="t('categories.rename.title', { name: renaming ? path(renaming) : '' })"
        :description="t('categories.rename.text')"
        :submit-label="t('form.save')"
        :busy="renameCategory.isLoading.value"
        :failure="failure"
        @submit="rename"
      >
        <TextField
          v-model="name"
          :label="t('categories.name')"
          :error="nameError"
          :maxlength="100"
          required
        />
        <div v-if="renaming?.key && renaming.name">
          <UiButton type="button" variant="outline" class="max-md:h-11" @click="saveName(null)">
            {{ t('categories.rename.reset') }}
          </UiButton>
        </div>
      </FormDialog>
      <FormDialog
        v-model:open="deleteOpen"
        :title="t('categories.delete.title', { name: deleting ? path(deleting) : '' })"
        :description="deleteText"
        :submit-label="t('categories.delete.confirm')"
        :busy="deleteCategory.isLoading.value"
        :failure="failure"
        destructive
        @submit="remove"
      >
        <SelectField
          v-model="replacement"
          :label="t('categories.delete.replacement')"
          :hint="t('categories.delete.hint')"
          :options="replacements"
        />
      </FormDialog>
    </template>
  </ViewFrame>
</template>

// SPDX-License-Identifier: Elastic-2.0

/** The space a page shows, kept in the address. Without a household it is the personal one. */
export function useSpaceChoice() {
  const { t } = useI18n()
  const route = useRoute()
  const router = useRouter()
  const session = useSessionStore()

  const options = computed(() => [
    { value: session.me?.personal_space_id ?? '', label: t('accounts.personal') },
    // A household has the id of its space.
    ...(session.household ? [{ value: session.household.id, label: session.household.name }] : []),
  ])
  const spaceId = computed({
    get: () =>
      options.value.find((option) => option.value === route.query.space)?.value ??
      session.me?.personal_space_id ??
      '',
    set: (space: string) => void router.replace({ query: { space } }),
  })

  return { spaceId, options }
}

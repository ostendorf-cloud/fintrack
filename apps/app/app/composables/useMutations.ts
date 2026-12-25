// SPDX-License-Identifier: Elastic-2.0

import { useMutation, useQueryCache } from '@pinia/colada'
import type { CsvMapping, Language, Schemas } from '@fintrack/api-client'

/** Every change the app makes. A change refreshes the reads it touches. */
export function useMutations() {
  const { $api } = useNuxtApp()
  const cache = useQueryCache()
  const session = useSessionStore()

  function refresh(...roots: string[]) {
    for (const root of roots) void cache.invalidateQueries({ key: [root] })
  }

  /** A change of the household changes who sees which account. */
  async function refreshHousehold() {
    await session.reload()
    refresh('household', 'invitations', 'received', 'accounts', 'transactions', 'pending')
  }

  const createHousehold = useMutation({
    mutation: async (name: string) => body(await $api.POST('/v1/households', { body: { name } })),
    onSettled: refreshHousehold,
  })
  const renameHousehold = useMutation({
    mutation: async (input: { id: string; name: string }) =>
      body(
        await $api.PATCH('/v1/households/{id}', {
          params: { path: { id: input.id } },
          body: { name: input.name },
        }),
      ),
    onSettled: refreshHousehold,
  })
  const leaveHousehold = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/households/{id}/leave', { params: { path: { id } } })
    },
    onSettled: refreshHousehold,
  })
  const invite = useMutation({
    mutation: async (input: { id: string; email: string }) =>
      body(
        await $api.POST('/v1/households/{id}/invitations', {
          params: { path: { id: input.id } },
          body: { email: input.email },
        }),
      ),
    onSettled: () => refresh('invitations'),
  })
  const withdrawInvitation = useMutation({
    mutation: async (input: { id: string; invitationId: string }) => {
      await $api.DELETE('/v1/households/{id}/invitations/{invitation_id}', {
        params: { path: { id: input.id, invitation_id: input.invitationId } },
      })
    },
    onSettled: () => refresh('invitations'),
  })
  const acceptInvitation = useMutation({
    mutation: async (id: string) =>
      body(await $api.POST('/v1/invitations/{id}/accept', { params: { path: { id } } })),
    onSettled: refreshHousehold,
  })
  const declineInvitation = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/invitations/{id}/decline', { params: { path: { id } } })
    },
    onSettled: () => refresh('received'),
  })

  const renameAccount = useMutation({
    mutation: async (input: { id: string; name: string }) =>
      body(
        await $api.PATCH('/v1/accounts/{id}', {
          params: { path: { id: input.id } },
          body: { name: input.name },
        }),
      ),
    onSettled: () => refresh('accounts', 'transactions', 'pending'),
  })
  const deleteAccount = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/accounts/{id}', { params: { path: { id } } })
    },
    // Only the list: the page of the deleted account is still open and would ask for it once more.
    onSuccess: () => {
      void cache.invalidateQueries({ key: ['accounts', 'list'] })
      refresh('transactions', 'pending')
    },
  })
  const assignAccount = useMutation({
    mutation: async (input: { id: string; assignment: Schemas['AssignmentInput'] }) =>
      body(
        await $api.PUT('/v1/accounts/{id}/assignment', {
          params: { path: { id: input.id } },
          body: input.assignment,
        }),
      ),
    onSettled: () => refresh('accounts', 'transactions', 'pending'),
  })

  const createAccount = useMutation({
    mutation: async (input: Schemas['AccountCreateInput']) =>
      body(await $api.POST('/v1/accounts', { body: input })),
    onSettled: () => refresh('accounts'),
  })
  const setBalance = useMutation({
    mutation: async (input: { id: string; balance: Schemas['BalanceInput'] }) =>
      body(
        await $api.PUT('/v1/accounts/{id}/balance', {
          params: { path: { id: input.id } },
          body: input.balance,
        }),
      ),
    onSettled: () => refresh('accounts'),
  })
  const addTransaction = useMutation({
    mutation: async (input: Schemas['TransactionCreateInput']) =>
      body(await $api.POST('/v1/transactions', { body: input })),
    onSettled: () => refresh('accounts', 'transactions'),
  })
  const changeTransaction = useMutation({
    mutation: async (input: { id: string; entry: Schemas['TransactionInput'] }) =>
      body(
        await $api.PUT('/v1/transactions/{id}', {
          params: { path: { id: input.id } },
          body: input.entry,
        }),
      ),
    onSettled: () => refresh('accounts', 'transactions'),
  })
  const removeTransaction = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/transactions/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('accounts', 'transactions'),
  })

  // An upload is a multipart body. The client only serializes JSON, so the form is built here.
  const previewImport = useMutation({
    mutation: async (input: { id: string; file: File; mapping?: CsvMapping }) =>
      body(
        await $api.POST('/v1/accounts/{id}/import-preview', {
          params: { path: { id: input.id } },
          body: { file: '' },
          bodySerializer: () => uploadForm(input.file, { mapping: input.mapping }),
        }),
      ),
  })
  const createImport = useMutation({
    mutation: async (input: {
      id: string
      file: File
      mapping?: CsvMapping
      digest: string
      include: number[]
      keepMapping: boolean
    }) =>
      body(
        await $api.POST('/v1/accounts/{id}/imports', {
          params: { path: { id: input.id } },
          body: { file: '', digest: '' },
          bodySerializer: () =>
            uploadForm(input.file, {
              mapping: input.mapping,
              digest: input.digest,
              include: input.include,
              keep_mapping: input.keepMapping,
            }),
        }),
      ),
    onSettled: () => refresh('accounts', 'transactions', 'imports'),
  })
  const undoImport = useMutation({
    mutation: async (input: { id: string; importId: string }) => {
      await $api.DELETE('/v1/accounts/{id}/imports/{import_id}', {
        params: { path: { id: input.id, import_id: input.importId } },
      })
    },
    onSettled: () => refresh('accounts', 'transactions', 'imports'),
  })

  const addApplication = useMutation({
    mutation: async (input: Schemas['BankApplicationInput']) =>
      body(await $api.POST('/v1/bank-applications', { body: input })),
    onSettled: () => refresh('applications'),
  })
  const deleteApplication = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/bank-applications/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('applications', 'banks'),
  })
  const addConnection = useMutation({
    mutation: async (input: Schemas['BankConnectionInput']) =>
      body(await $api.POST('/v1/bank-connections', { body: input })),
    onSettled: () => refresh('connections'),
  })
  const authorizeConnection = useMutation({
    mutation: async (input: { id: string; locale: Language }) =>
      body(
        await $api.POST('/v1/bank-connections/{id}/authorize', {
          params: { path: { id: input.id } },
          body: { locale: input.locale },
        }),
      ),
  })
  const syncConnection = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/bank-connections/{id}/sync', { params: { path: { id } } })
    },
    onSettled: () => refresh('connections'),
  })
  const removeConnection = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/bank-connections/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('connections', 'accounts', 'pending'),
  })

  const deleteMe = useMutation({
    mutation: async () => {
      await $api.DELETE('/v1/me')
    },
  })

  return {
    createHousehold,
    renameHousehold,
    leaveHousehold,
    invite,
    withdrawInvitation,
    acceptInvitation,
    declineInvitation,
    renameAccount,
    deleteAccount,
    assignAccount,
    createAccount,
    setBalance,
    addTransaction,
    changeTransaction,
    removeTransaction,
    previewImport,
    createImport,
    undoImport,
    addApplication,
    deleteApplication,
    addConnection,
    authorizeConnection,
    syncConnection,
    removeConnection,
    deleteMe,
  }
}

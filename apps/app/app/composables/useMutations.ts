// SPDX-License-Identifier: Elastic-2.0

import { useMutation, useQueryCache } from '@pinia/colada'
import type { CsvMapping, Language, Schemas } from '@cashflut/api-client'

/** Every change the app makes. A change refreshes the reads it touches. */
export function useMutations() {
  const { $api } = useNuxtApp()
  const cache = useQueryCache()
  const session = useSessionStore()

  /** Resolves when the reads on the screen are there again. */
  function reread(...roots: string[]) {
    // A budget and a project add up the same transactions as the statistics.
    const all = new Set(roots.includes('statistics') ? [...roots, 'budgets', 'projects'] : roots)
    // Goals count balances, and the forecast balances, transactions and contracts.
    if (['statistics', 'contracts', 'accounts'].some((root) => all.has(root))) {
      all.add('goals')
      all.add('forecast')
    }
    return Promise.all([...all].map((root) => cache.invalidateQueries({ key: [root] })))
  }

  function refresh(...roots: string[]) {
    void reread(...roots)
  }

  /** A change of the household changes who sees which account. */
  async function refreshHousehold() {
    await session.reload()
    refresh(
      'household',
      'invitations',
      'received',
      'accounts',
      'transactions',
      'statistics',
      'pending',
      'categories',
      'rules',
      'contracts',
      'conversations',
      'ai',
    )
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
    onSettled: () => refresh('accounts', 'transactions', 'pending', 'statistics', 'contracts'),
  })
  const deleteAccount = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/accounts/{id}', { params: { path: { id } } })
    },
    // Only the list: the page of the deleted account is still open and would ask for it once more.
    onSuccess: () => {
      void cache.invalidateQueries({ key: ['accounts', 'list'] })
      refresh('transactions', 'pending', 'statistics', 'contracts')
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
    // A move can copy categories into the other space.
    onSettled: () =>
      refresh('accounts', 'transactions', 'pending', 'categories', 'rules', 'statistics', 'contracts'),
  })

  const createAccount = useMutation({
    mutation: async (input: Schemas['AccountCreateInput']) =>
      body(await $api.POST('/v1/accounts', { body: input })),
    // An IBAN makes payments to the new account transfers.
    onSettled: () => refresh('accounts', 'transactions', 'statistics', 'contracts'),
  })
  const setBalance = useMutation({
    mutation: async (input: { id: string; balance: Schemas['BalanceInput'] }) =>
      body(
        await $api.PUT('/v1/accounts/{id}/balance', {
          params: { path: { id: input.id } },
          body: input.balance,
        }),
      ),
    onSettled: () => refresh('accounts', 'statistics', 'contracts'),
  })
  const addTransaction = useMutation({
    mutation: async (input: Schemas['TransactionCreateInput']) =>
      body(await $api.POST('/v1/transactions', { body: input })),
    onSettled: () => refresh('accounts', 'transactions', 'statistics', 'contracts'),
  })
  const changeTransaction = useMutation({
    mutation: async (input: { id: string; entry: Schemas['TransactionInput'] }) =>
      body(
        await $api.PUT('/v1/transactions/{id}', {
          params: { path: { id: input.id } },
          body: input.entry,
        }),
      ),
    onSettled: () => refresh('accounts', 'transactions', 'statistics', 'contracts'),
  })
  const removeTransaction = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/transactions/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('accounts', 'transactions', 'statistics', 'contracts'),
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
    onSettled: () => refresh('accounts', 'transactions', 'imports', 'statistics', 'contracts'),
  })
  const undoImport = useMutation({
    mutation: async (input: { id: string; importId: string }) => {
      await $api.DELETE('/v1/accounts/{id}/imports/{import_id}', {
        params: { path: { id: input.id, import_id: input.importId } },
      })
    },
    onSettled: () => refresh('accounts', 'transactions', 'imports', 'statistics', 'contracts'),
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
    onSettled: () => refresh('connections', 'accounts', 'pending', 'statistics', 'contracts'),
  })

  const refreshSorting = () => refresh('categories', 'rules', 'transactions', 'statistics', 'contracts')

  const createCategory = useMutation({
    mutation: async (input: Schemas['CategoryInput']) =>
      body(await $api.POST('/v1/categories', { body: input })),
    onSettled: refreshSorting,
  })
  const renameCategory = useMutation({
    mutation: async (input: { id: string; name: string | null }) =>
      body(
        await $api.PATCH('/v1/categories/{id}', {
          params: { path: { id: input.id } },
          body: { name: input.name },
        }),
      ),
    onSettled: refreshSorting,
  })
  const deleteCategory = useMutation({
    mutation: async (input: { id: string; replacementId?: string }) => {
      await $api.DELETE('/v1/categories/{id}', {
        params: { path: { id: input.id }, query: { replacement_id: input.replacementId } },
      })
    },
    onSettled: refreshSorting,
  })
  const saveRule = useMutation({
    mutation: async (input: { id?: string; rule: Schemas['CategoryRuleInput'] }) =>
      body(
        input.id
          ? await $api.PUT('/v1/category-rules/{id}', {
              params: { path: { id: input.id } },
              body: input.rule,
            })
          : await $api.POST('/v1/category-rules', { body: input.rule }),
      ),
    onSettled: refreshSorting,
  })
  const deleteRule = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/category-rules/{id}', { params: { path: { id } } })
    },
    onSettled: refreshSorting,
  })
  // A preview stores nothing, so it refreshes nothing.
  const previewRule = useMutation({
    mutation: async (input: Schemas['CategoryRulePreviewInput']) =>
      body(await $api.POST('/v1/category-rules/preview', { body: input })),
  })
  const setCategory = useMutation({
    mutation: async (input: { id: string; categoryId: string | null }) =>
      body(
        await $api.PUT('/v1/transactions/{id}/category', {
          params: { path: { id: input.id } },
          body: { category_id: input.categoryId },
        }),
      ),
    onSettled: () => refresh('transactions', 'statistics', 'contracts'),
  })
  const resetCategory = useMutation({
    mutation: async (id: string) =>
      body(await $api.DELETE('/v1/transactions/{id}/category', { params: { path: { id } } })),
    onSettled: () => refresh('transactions', 'statistics', 'contracts'),
  })

  // Accepting and dismissing wait for the list: the focus goes to what is left of it.
  const acceptSuggestion = useMutation({
    mutation: async (input: { id: string; categoryId: string }) =>
      body(
        await $api.PUT('/v1/transactions/{id}/category', {
          params: { path: { id: input.id } },
          body: { category_id: input.categoryId },
        }),
      ),
    onSettled: () => reread('transactions', 'statistics', 'contracts'),
  })
  const dismissSuggestion = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/transactions/{id}/category-suggestion', { params: { path: { id } } })
    },
    onSettled: () => reread('transactions', 'statistics'),
  })
  // Switching off removes the suggestions.
  const setAiEnabled = useMutation({
    mutation: async (input: { spaceId: string; enabled: boolean }) =>
      body(
        await $api.PUT('/v1/spaces/{id}/ai', {
          params: { path: { id: input.spaceId } },
          body: { enabled: input.enabled },
        }),
      ),
    onSettled: () => refresh('ai', 'transactions', 'statistics'),
  })

  const createContract = useMutation({
    mutation: async (input: Schemas['ContractInput']) =>
      body(await $api.POST('/v1/contracts', { body: input })),
    onSettled: () => refresh('contracts'),
  })
  const updateContract = useMutation({
    mutation: async (input: { id: string; contract: Schemas['ContractInput'] }) =>
      body(
        await $api.PUT('/v1/contracts/{id}', {
          params: { path: { id: input.id } },
          body: input.contract,
        }),
      ),
    onSettled: () => refresh('contracts'),
  })
  const deleteContract = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/contracts/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('contracts'),
  })
  const rejectSuggestion = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/contract-suggestions/{id}/reject', { params: { path: { id } } })
    },
    onSettled: () => refresh('contracts'),
  })
  const restoreSuggestion = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/contract-rejections/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('contracts'),
  })

  const createBudget = useMutation({
    mutation: async (input: Schemas['BudgetInput']) => body(await $api.POST('/v1/budgets', { body: input })),
    onSettled: () => refresh('budgets'),
  })
  const updateBudget = useMutation({
    mutation: async (input: { id: string; budget: Schemas['BudgetUpdate'] }) =>
      body(
        await $api.PUT('/v1/budgets/{id}', {
          params: { path: { id: input.id } },
          body: input.budget,
        }),
      ),
    onSettled: () => refresh('budgets'),
  })
  const deleteBudget = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/budgets/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('budgets'),
  })

  const createGoal = useMutation({
    mutation: async (input: Schemas['GoalInput']) => body(await $api.POST('/v1/goals', { body: input })),
    onSettled: () => refresh('goals', 'forecast'),
  })
  const updateGoal = useMutation({
    mutation: async (input: { id: string; goal: Schemas['GoalUpdate'] }) =>
      body(await $api.PUT('/v1/goals/{id}', { params: { path: { id: input.id } }, body: input.goal })),
    onSettled: () => refresh('goals', 'forecast'),
  })
  const deleteGoal = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/goals/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('goals', 'forecast'),
  })

  const createProject = useMutation({
    mutation: async (input: Schemas['ProjectInput']) =>
      body(await $api.POST('/v1/projects', { body: input })),
    onSettled: () => refresh('projects'),
  })
  const updateProject = useMutation({
    mutation: async (input: { id: string; project: Schemas['ProjectUpdate'] }) =>
      body(await $api.PUT('/v1/projects/{id}', { params: { path: { id: input.id } }, body: input.project })),
    onSettled: () => refresh('projects'),
  })
  const closeProject = useMutation({
    mutation: async (id: string) =>
      body(await $api.POST('/v1/projects/{id}/close', { params: { path: { id } } })),
    onSettled: () => reread('projects'),
  })
  const reopenProject = useMutation({
    mutation: async (id: string) =>
      body(await $api.POST('/v1/projects/{id}/reopen', { params: { path: { id } } })),
    onSettled: () => reread('projects'),
  })
  const deleteProject = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/projects/{id}', { params: { path: { id } } })
    },
    // Only the list: the page of the deleted project is still open and would ask for it once more.
    onSuccess: () => {
      void cache.invalidateQueries({ key: ['projects', 'list'] })
      refresh('transactions')
    },
  })
  // What a project holds shows on its page and on the rows of the transactions.
  const refreshLinks = () => refresh('projects', 'transactions')
  const addProjectTransaction = useMutation({
    mutation: async (input: { id: string; transactionId: string }) =>
      body(
        await $api.PUT('/v1/projects/{id}/transactions/{transaction_id}', {
          params: { path: { id: input.id, transaction_id: input.transactionId } },
        }),
      ),
    onSettled: refreshLinks,
  })
  const removeProjectTransaction = useMutation({
    mutation: async (input: { id: string; transactionId: string }) => {
      await $api.DELETE('/v1/projects/{id}/transactions/{transaction_id}', {
        params: { path: { id: input.id, transaction_id: input.transactionId } },
      })
    },
    // Awaited: the page of the project moves the focus once the row is gone.
    onSettled: () => reread('projects', 'transactions'),
  })
  const changeProjectSelection = useMutation({
    mutation: async (input: { id: string; action: 'add' | 'remove'; ids: string[] }) => {
      const request = { params: { path: { id: input.id } }, body: { transaction_ids: input.ids } }
      return body(
        input.action === 'add'
          ? await $api.POST('/v1/projects/{id}/add-transactions', request)
          : await $api.POST('/v1/projects/{id}/remove-transactions', request),
      )
    },
    onSettled: refreshLinks,
  })

  const createConversation = useMutation({
    mutation: async (question: string) => body(await $api.POST('/v1/conversations', { body: { question } })),
    onSettled: () => refresh('conversations', 'ai'),
  })
  const askQuestion = useMutation({
    mutation: async (input: { id: string; question: string }) =>
      body(
        await $api.POST('/v1/conversations/{id}/questions', {
          params: { path: { id: input.id } },
          body: { question: input.question },
        }),
      ),
    onSettled: () => reread('conversations', 'ai'),
  })
  const deleteConversation = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/conversations/{id}', { params: { path: { id } } })
    },
    // Only the list: the page of the deleted conversation is still open and would ask for it again.
    onSuccess: () => void cache.invalidateQueries({ key: ['conversations', 'list'] }),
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
    createCategory,
    renameCategory,
    deleteCategory,
    saveRule,
    deleteRule,
    previewRule,
    setCategory,
    resetCategory,
    acceptSuggestion,
    dismissSuggestion,
    setAiEnabled,
    createContract,
    updateContract,
    deleteContract,
    rejectSuggestion,
    restoreSuggestion,
    createBudget,
    updateBudget,
    deleteBudget,
    createGoal,
    updateGoal,
    deleteGoal,
    createProject,
    updateProject,
    closeProject,
    reopenProject,
    deleteProject,
    addProjectTransaction,
    removeProjectTransaction,
    changeProjectSelection,
    createConversation,
    askQuestion,
    deleteConversation,
    deleteMe,
  }
}

// SPDX-License-Identifier: Elastic-2.0

export type ViewStatus = 'loading' | 'error' | 'empty' | 'content'

/**
 * Picks one of the four states of a view. A failed refresh keeps the content that is there: the
 * view stays content and the frame shows the error.
 */
export function pickViewStatus(status: 'pending' | 'error' | 'success', count: number): ViewStatus {
  if (status === 'pending') return 'loading'
  if (count > 0) return 'content'
  return status === 'error' ? 'error' : 'empty'
}

interface List {
  status: 'pending' | 'error' | 'success'
  count: number
}

/**
 * The state of a view with the booked and the pending transactions. It is empty only when both
 * lists are. A failed read of the pending ones alone does not hide the view.
 */
export function pickTransactionsStatus(booked: List, pending: List): ViewStatus {
  if (booked.status === 'pending') return 'loading'
  if (booked.count > 0 || pending.count > 0) return 'content'
  if (pending.status === 'pending') return 'loading'
  if (booked.status === 'error') return 'error'
  return pending.status === 'error' ? 'content' : 'empty'
}

export function useViewState(
  query: { status: Ref<'pending' | 'error' | 'success'> },
  count: MaybeRefOrGetter<number>,
) {
  return computed(() => pickViewStatus(query.status.value, toValue(count)))
}

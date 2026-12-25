// SPDX-License-Identifier: Elastic-2.0

import { toast } from 'vue-sonner'

/** The visible result of a change: a toast with the text, or with the message of the error. */
export function useNotify() {
  const errorText = useErrorText()
  return {
    success(text: string) {
      toast.success(text)
    },
    failure(error: unknown) {
      toast.error(errorText(error))
    },
  }
}

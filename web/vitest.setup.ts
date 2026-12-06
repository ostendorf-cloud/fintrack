// jest-dom's matchers, so an assertion reads as what a user would see.
import '@testing-library/jest-dom/vitest'

import { cleanup } from '@testing-library/vue'
import { afterEach } from 'vitest'

// Testing Library registers this itself only when Vitest runs with globals.
afterEach(cleanup)

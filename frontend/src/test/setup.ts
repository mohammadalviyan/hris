import '@testing-library/jest-dom/vitest'

import { configureZodIndonesian } from '@/lib/zod-id'

configureZodIndonesian()

// jsdom belum punya ResizeObserver; komponen Radix (mis. Checkbox) memakainya untuk mengukur.
if (!('ResizeObserver' in globalThis)) {
  globalThis.ResizeObserver = class {
    observe() {
      // tidak ada layout di jsdom
    }
    unobserve() {
      // tidak ada layout di jsdom
    }
    disconnect() {
      // tidak ada layout di jsdom
    }
  }
}

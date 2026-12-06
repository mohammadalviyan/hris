import '@testing-library/jest-dom/vitest'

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

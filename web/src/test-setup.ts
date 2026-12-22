import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

// Node 25 exposes an incomplete native localStorage without --localstorage-file.
// Give the browser test environment standard per-suite Storage semantics.
const storage = new Map<string, string>()
Object.defineProperty(window, 'localStorage', { configurable: true, value: {
  getItem: (key: string) => storage.get(key) ?? null,
  setItem: (key: string, value: string) => { storage.set(key, String(value)) },
  removeItem: (key: string) => { storage.delete(key) },
  clear: () => storage.clear(),
  key: (index: number) => [...storage.keys()][index] ?? null,
  get length() { return storage.size },
} })

// jsdom 31 implements pointer capture but throws when a synthetic pointer was
// never registered as active. The UI only needs the browser default; swallowing
// the missing-pointer error keeps pointer drag tests faithful to real browsers.
for (const name of ['setPointerCapture', 'releasePointerCapture'] as const) {
  const original = Element.prototype[name]
  if (typeof original === 'function') {
    Object.defineProperty(Element.prototype, name, {
      configurable: true,
      value(this: Element, pointerId: number) {
        try { original.call(this, pointerId) } catch { /* pointer not active in jsdom */ }
      },
    })
  }
}

afterEach(() => { cleanup(); window.history.replaceState(null,'','/'); window.localStorage.clear(); vi.restoreAllMocks(); vi.useRealTimers() })

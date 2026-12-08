// Reversing collapseTransition mid-slide must continue from the current height.
import { beforeEach, describe, expect, it, vi } from 'vitest'

type Call = { keyframes: unknown; resolve: () => void; stop: ReturnType<typeof vi.fn> }
const calls: Call[] = []
vi.mock('motion', () => ({
  animate: vi.fn((_el: unknown, keyframes: unknown) => {
    let resolve!: () => void
    const finished = new Promise<void>((r) => (resolve = r))
    const stop = vi.fn()
    calls.push({ keyframes, resolve, stop })
    return { stop, finished, cancel: vi.fn(), complete: vi.fn(), then: finished.then.bind(finished) }
  }),
}))

const px = (v: unknown) => (typeof v === 'number' ? v : parseFloat(String(v)))
const heights = (k: unknown): number[] => {
  const h = (k as { height?: unknown })?.height
  return (Array.isArray(h) ? h : [h]).map(px)
}

// jsdom has no layout: give the box a live height of 120 of a full 300.
function box(current: number, full: number) {
  const el = document.createElement('div')
  el.style.height = `${current}px`
  for (const k of ['offsetHeight', 'clientHeight']) Object.defineProperty(el, k, { get: () => current })
  Object.defineProperty(el, 'scrollHeight', { get: () => full })
  el.getBoundingClientRect = () => ({ height: current, width: 100, top: 0, left: 0, right: 100, bottom: current, x: 0, y: 0, toJSON() {} }) as DOMRect
  document.body.append(el)
  return el
}

beforeEach(() => {
  calls.length = 0
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }))
})

describe('collapseTransition reversal', () => {
  it('closing mid-open starts from the current height, not the full height', async () => {
    const { collapseTransition } = await import('@/lib/collapse')
    const el = box(120, 300)
    collapseTransition.onEnter(el, () => {})
    collapseTransition.onLeave(el, () => {})
    const last = heights(calls.at(-1)!.keyframes)
    expect(last[0]).toBeCloseTo(120, 0)
    expect(last.at(-1)).toBe(0)
  })

  it('opening mid-close starts from the current height, not 0', async () => {
    const { collapseTransition } = await import('@/lib/collapse')
    const el = box(120, 300)
    collapseTransition.onLeave(el, () => {})
    collapseTransition.onEnter(el, () => {})
    const last = heights(calls.at(-1)!.keyframes)
    expect(last[0]).toBeCloseTo(120, 0)
    expect(last.at(-1)).toBe(300)
  })

  it('a fresh open from rest still runs 0 → full and calls done', async () => {
    const { collapseTransition } = await import('@/lib/collapse')
    const el = box(0, 300)
    el.style.removeProperty('height')
    const done = vi.fn()
    collapseTransition.onEnter(el, done)
    expect(heights(calls.at(-1)!.keyframes)).toEqual([0, 300])
    calls.at(-1)!.resolve()
    await vi.waitFor(() => expect(done).toHaveBeenCalled())
  })

  it('reduced motion skips the animation and calls done', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener() {}, removeEventListener() {} }))
    const { collapseTransition } = await import('@/lib/collapse')
    const done = vi.fn()
    collapseTransition.onEnter(box(0, 300), done)
    expect(done).toHaveBeenCalled()
    expect(calls).toHaveLength(0)
  })
})

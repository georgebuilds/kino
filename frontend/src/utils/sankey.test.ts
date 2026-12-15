import { describe, it, expect } from 'vitest'
import { computeSankeyLinks, type SankeyNodeLayout } from './sankey'

describe('computeSankeyLinks', () => {
  it('keeps ribbon bands within source and target node heights even when outgoing links exceed node value', () => {
    const left: SankeyNodeLayout[] = [
      { id: 'inc-1', name: 'Salary', color: '#1A8A61', valueCents: 5000, x: 148, y: 16, height: 200 },
    ]
    const right: SankeyNodeLayout[] = [
      { id: 'exp-1', name: 'Rent', color: '#6D4C9E', valueCents: 15000, x: 500, y: 16, height: 150 },
      { id: 'exp-2', name: 'Food', color: '#C4603A', valueCents: 5000, x: 500, y: 174, height: 50 },
    ]
    const links = [
      { sourceId: 'inc-1', targetId: 'exp-1', valueCents: 15000, color: '#1A8A61' },
      { sourceId: 'inc-1', targetId: 'exp-2', valueCents: 5000, color: '#1A8A61' },
    ]
    const rightColors = new Map(right.map(n => [n.id, n.color]))

    const layouts = computeSankeyLinks(left, right, links, rightColors)
    expect(layouts).toHaveLength(2)

    const maxSy1 = Math.max(...layouts.map(l => l.sy1))
    expect(maxSy1).toBeCloseTo(left[0].y + left[0].height, 6)
    expect(maxSy1).toBeLessThanOrEqual(left[0].y + left[0].height + 1e-6)

    expect(layouts[0].ty1).toBeLessThanOrEqual(right[0].y + right[0].height + 1e-6)
    expect(layouts[1].ty1).toBeLessThanOrEqual(right[1].y + right[1].height + 1e-6)
  })

  it('fills proportional target height for balanced deficit links where link sum equals income', () => {
    const left: SankeyNodeLayout[] = [
      { id: 'inc-1', name: 'Salary', color: '#1A8A61', valueCents: 5000, x: 148, y: 16, height: 200 },
    ]
    const right: SankeyNodeLayout[] = [
      { id: 'exp-1', name: 'Rent', color: '#6D4C9E', valueCents: 10000, x: 500, y: 16, height: 200 },
    ]
    const links = [
      { sourceId: 'inc-1', targetId: 'exp-1', valueCents: 5000, color: '#1A8A61' },
    ]
    const rightColors = new Map(right.map(n => [n.id, n.color]))

    const layouts = computeSankeyLinks(left, right, links, rightColors)
    expect(layouts[0].sy1 - layouts[0].sy0).toBeCloseTo(200, 6)
    expect(layouts[0].ty1 - layouts[0].ty0).toBeCloseTo(100, 6)
  })
})

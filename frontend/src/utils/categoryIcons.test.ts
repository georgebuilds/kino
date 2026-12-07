import { describe, it, expect } from 'vitest'
import { Tag, Home, Utensils } from 'lucide-vue-next'
import { ICON_OPTIONS, ICON_MAP, iconComponent, COLOR_SWATCHES } from './categoryIcons'

describe('categoryIcons', () => {
  it('resolves known icons and falls back to Tag for unknown names', () => {
    expect(iconComponent('home')).toBe(Home)
    expect(iconComponent('utensils')).toBe(Utensils)
    expect(iconComponent('nonexistent-icon')).toBe(Tag)
    expect(iconComponent('')).toBe(Tag)
  })

  it('has unique icon names matching ICON_MAP', () => {
    const names = ICON_OPTIONS.map(o => o.name)
    expect(new Set(names).size).toBe(names.length)
    expect(Object.keys(ICON_MAP).length).toBe(names.length)
  })

  it('provides valid hex color swatches', () => {
    expect(COLOR_SWATCHES.length).toBeGreaterThan(0)
    for (const swatch of COLOR_SWATCHES) {
      expect(swatch).toMatch(/^#[0-9A-Fa-f]{6}$/)
    }
  })
})

export interface SankeyNodeLayout {
  id:         string
  name:       string
  color:      string
  valueCents: number
  x:          number
  y:          number
  height:     number
}

export interface SankeyLinkInput {
  sourceId:   string
  targetId:   string
  valueCents: number
  color:      string
}

export interface SankeyLinkLayout {
  sourceId:    string
  targetId:    string
  color:       string
  targetColor: string
  valueCents:  number
  sy0:         number
  sy1:         number
  ty0:         number
  ty1:         number
}

/**
 * Computes ribbon vertical bounds for each Sankey link. Dividing by the max of
 * a node's own value and its total incident link sum ensures ribbons never
 * overflow past the node bar even for unbalanced/deficit-month flows.
 */
export function computeSankeyLinks(
  leftLayouts: SankeyNodeLayout[],
  rightLayouts: SankeyNodeLayout[],
  links: SankeyLinkInput[],
  rightColorByID: Map<string, string>,
): SankeyLinkLayout[] {
  const leftByID = new Map(leftLayouts.map(n => [n.id, n]))
  const rightByID = new Map(rightLayouts.map(n => [n.id, n]))

  const srcLinkSum = new Map<string, number>()
  const tgtLinkSum = new Map<string, number>()
  for (const link of links) {
    if (!leftByID.has(link.sourceId) || !rightByID.has(link.targetId) || link.valueCents <= 0) {
      continue
    }
    srcLinkSum.set(link.sourceId, (srcLinkSum.get(link.sourceId) ?? 0) + link.valueCents)
    tgtLinkSum.set(link.targetId, (tgtLinkSum.get(link.targetId) ?? 0) + link.valueCents)
  }

  const srcFill = new Map(leftLayouts.map(n => [n.id, n.y]))
  const tgtFill = new Map(rightLayouts.map(n => [n.id, n.y]))

  const layouts: SankeyLinkLayout[] = []
  for (const link of links) {
    const src = leftByID.get(link.sourceId)
    const tgt = rightByID.get(link.targetId)
    if (!src || !tgt || link.valueCents <= 0) continue

    const srcDenom = Math.max(src.valueCents, srcLinkSum.get(link.sourceId) ?? 0)
    const tgtDenom = Math.max(tgt.valueCents, tgtLinkSum.get(link.targetId) ?? 0)

    const srcH = srcDenom > 0 ? (link.valueCents / srcDenom) * src.height : 0
    const tgtH = tgtDenom > 0 ? (link.valueCents / tgtDenom) * tgt.height : 0

    const sy0 = srcFill.get(link.sourceId)!
    const ty0 = tgtFill.get(link.targetId)!

    srcFill.set(link.sourceId, sy0 + srcH)
    tgtFill.set(link.targetId, ty0 + tgtH)

    layouts.push({
      sourceId:    link.sourceId,
      targetId:    link.targetId,
      color:       link.color,
      targetColor: rightColorByID.get(link.targetId) ?? link.color,
      valueCents:  link.valueCents,
      sy0, sy1: sy0 + srcH,
      ty0, ty1: ty0 + tgtH,
    })
  }

  return layouts
}

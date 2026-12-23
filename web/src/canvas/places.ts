/** Where a piece goes by itself, on a canvas of 4 by 5: its centre as a share
 *  of the canvas, its height as a share of the canvas's, and its layer. */
export type Place = { x: number; y: number; h: number; layer: number }

export const places: Record<string, Place> = {
  outerwear: { x: 0.27, y: 0.3, h: 0.42, layer: 1 },
  bottom: { x: 0.55, y: 0.63, h: 0.4, layer: 2 },
  onepiece: { x: 0.55, y: 0.42, h: 0.62, layer: 2 },
  top: { x: 0.55, y: 0.27, h: 0.36, layer: 3 },
  shoes: { x: 0.55, y: 0.91, h: 0.15, layer: 4 },
  scarf: { x: 0.2, y: 0.66, h: 0.22, layer: 5 },
  belt: { x: 0.82, y: 0.48, h: 0.1, layer: 6 },
  bag: { x: 0.84, y: 0.66, h: 0.2, layer: 6 },
  hat: { x: 0.84, y: 0.1, h: 0.14, layer: 6 },
  tie: { x: 0.82, y: 0.28, h: 0.22, layer: 6 },
}

const middle: Place = { x: 0.5, y: 0.5, h: 0.3, layer: 6 }
export const placeOf = (slot: string): Place => places[slot] ?? middle

/** The order pieces are listed and reached with the keyboard: head to toe. */
export const slotOrder = ['top', 'onepiece', 'bottom', 'outerwear', 'shoes', 'belt', 'bag', 'hat', 'tie', 'scarf']

// The occasion and style last chosen on Today. The canvas's advice uses them too.
export type Moment = { occasion: string; style: string }

const key = 'wardrobe.moment'

export function lastMoment(): Moment {
  try {
    const m = JSON.parse(localStorage.getItem(key) ?? '') as Partial<Moment>
    if (typeof m.occasion === 'string' && typeof m.style === 'string') return { occasion: m.occasion, style: m.style }
  } catch {
    // never chosen, or storage is switched off
  }
  return { occasion: 'everyday', style: 'casual' }
}

export function keepMoment({ occasion, style }: Moment) {
  try {
    localStorage.setItem(key, JSON.stringify({ occasion, style }))
  } catch {
    // then it is asked again next time
  }
}

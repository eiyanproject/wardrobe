// Following the tagger's look at a photo, and the words for how it goes.
import { tagJob, tagAgain, type TagJob, type Tagged } from './api'

export const words = {
  looking: 'Looking at your photo\u2026',
  off: 'Automatic tags are off right now. You can fill this in by hand.',
  slow: 'This takes longer than usual. You can fill this in by hand.',
  failed: 'Your photo could not be read automatically.',
}

const pause = (ms: number, signal: AbortSignal) =>
  new Promise<void>((done) => {
    const t = setTimeout(done, ms)
    signal.addEventListener('abort', () => { clearTimeout(t); done() }, { once: true })
  })

export type Progress = { say: (text: string) => void; retry: (again: (() => void) | null) => void }

/**
 * Asks for the job every second, at most 60 times, and gives its result to
 * use. signal ends it: the page was left, or another photo chosen.
 */
export async function follow(job: TagJob | null, p: Progress, use: (t: Tagged) => string, signal: AbortSignal): Promise<void> {
  if (signal.aborted) return // the photo was taken away during its upload
  p.retry(null)
  let now = job
  for (let i = 0; now && i < 60; i++) {
    if (now.state === 'done') return p.say(now.result ? use(now.result) : '')
    if (now.state === 'failed') {
      const { photo_id } = now
      p.say(words.failed)
      p.retry(() => void again(photo_id, p, use, signal))
      return
    }
    p.say(now.tagger === 'ok' ? words.looking : words.off)
    await pause(1000, signal)
    if (signal.aborted) return
    // A lost answer is no reason to stop asking.
    now = await tagJob(now.id, signal).catch(() => now)
    if (signal.aborted) return
  }
  p.say(now?.tagger === 'ok' ? words.slow : words.off)
}

async function again(photo: number, p: Progress, use: (t: Tagged) => string, signal: AbortSignal) {
  p.retry(null)
  p.say(words.looking)
  const job = await tagAgain(photo).catch(() => null)
  if (!signal.aborted) await follow(job, p, use, signal)
}

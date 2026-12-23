/** "today", "yesterday" or "on 22 December". Both are YYYY-MM-DD. */
export function when(day: string, today: string): string {
  const date = (s: string) => new Date(`${s}T00:00:00Z`)
  const ago = (date(today).getTime() - date(day).getTime()) / 86_400_000
  if (ago === 0) return 'today'
  if (ago === 1) return 'yesterday'
  const year = day.slice(0, 4) === today.slice(0, 4) ? {} : { year: 'numeric' as const }
  return `on ${date(day).toLocaleDateString('en-GB', { day: 'numeric', month: 'long', timeZone: 'UTC', ...year })}`
}

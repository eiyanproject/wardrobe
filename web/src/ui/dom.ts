type Child = Node | string | null | undefined | false
type Props = Record<string, unknown>

/**
 * Makes an element. Text is always text, never HTML. on... props are
 * listeners, true/false switch an attribute, null leaves it out.
 */
export function el<K extends keyof HTMLElementTagNameMap>(tag: K, props: Props = {}, ...children: Child[]): HTMLElementTagNameMap[K] {
  const e = document.createElement(tag)
  for (const [k, v] of Object.entries(props)) {
    if (v === null || v === undefined || v === false) continue
    if (k.startsWith('on') && typeof v === 'function') e.addEventListener(k.slice(2), v as EventListener)
    else if (k.startsWith('--')) e.style.setProperty(k, String(v))
    else if (k === 'value' || k === 'checked') Object.assign(e, { [k]: v })
    else e.setAttribute(k, v === true ? '' : String(v))
  }
  e.append(...children.filter((c): c is Node | string => c !== null && c !== undefined && c !== false))
  return e
}

export const plural = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`

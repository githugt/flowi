// The press of a key button (app.css `button.key`). `:active` lasts only as long as the pointer is held, so a quick
// click showed for a frame or two: this holds the key down for a moment at least, then lets it spring back and rings it.

/** The least time a pressed key stays down. */
export const PRESS_HOLD_MS = 110

const keyOf = (target: EventTarget | null) => (target instanceof Element ? target.closest<HTMLButtonElement>('button.key:not(:disabled, [aria-disabled="true"])') : null)

export function installPress(win: Window): () => void {
  let held: { key: HTMLButtonElement; at: number } | null = null

  function down(key: HTMLButtonElement | null) {
    if (!key) return
    key.classList.remove('key-ring')
    key.classList.add('key-down')
    held = { key, at: Date.now() }
  }

  // The ring is for a press that was let go on the key: one dragged off it does nothing, so it gets none.
  function release(ring: boolean) {
    if (!held) return
    const { key, at } = held
    held = null
    win.setTimeout(() => {
      key.classList.remove('key-down')
      if (ring) key.classList.add('key-ring')
    }, Math.max(0, PRESS_HOLD_MS - (Date.now() - at)))
  }

  const pointerdown = (e: PointerEvent) => {
    if (e.button === 0) down(keyOf(e.target))
  }
  const pointerup = (e: PointerEvent) => release(!!held && keyOf(e.target) === held.key)
  const keydown = (e: KeyboardEvent) => {
    if ((e.key === 'Enter' || e.key === ' ') && !e.repeat) down(keyOf(e.target))
  }
  const keyup = () => release(true)
  const cancel = () => release(false)
  const ended = (e: AnimationEvent) => {
    if (e.animationName === 'keyring' && e.target instanceof Element) e.target.classList.remove('key-ring')
  }

  // Captured, so a dialog that stops the event on its way up does not leave its buttons without a press.
  const heard = [['pointerdown', pointerdown], ['pointerup', pointerup], ['pointercancel', cancel], ['keydown', keydown], ['keyup', keyup], ['blur', cancel], ['animationend', ended]] as const
  for (const [name, run] of heard) win.addEventListener(name, run as EventListener, name !== 'blur')
  return () => {
    for (const [name, run] of heard) win.removeEventListener(name, run as EventListener, name !== 'blur')
  }
}

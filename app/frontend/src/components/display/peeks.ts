// What a PeekList tells its rows: which one the pointer rests on, and which are held open by a click.
export interface Peeks {
  readonly hovered: symbol | null
  readonly pinned: Set<symbol>
  hover(id: symbol | null): void
}

export const PEEKS = Symbol('peeks')

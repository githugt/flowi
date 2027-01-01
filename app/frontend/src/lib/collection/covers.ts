// A collection's own colour, the same wherever it is named, for as long as it has the same id.
const COVERS = ['var(--c-pink)', 'var(--c-blue)', 'var(--c-teal)', 'var(--c-purple)', 'var(--c-amber)', 'var(--c-green)']

export const coverOf = (id: string) => COVERS[[...id].reduce((n, ch) => n + ch.charCodeAt(0), 0) % COVERS.length]!

// The kinds of thing that can be made, as the row of tiles at the top of the + menu and of a tree row's menu.
// Before: each menu listed them as seven lines that all began "New", which pushed everything else down.

export const KINDS = {
  request: { short: 'HTTP', label: 'New request', icon: 'globe', tone: 'var(--v-PUT)' },
  async: { short: 'Message', label: 'New message request', icon: 'message', tone: 'var(--v-MQTT)' },
  graphql: { short: 'GraphQL', label: 'New GraphQL request', icon: 'graphql', tone: 'var(--v-GQL)' },
  grpc: { short: 'gRPC', label: 'New gRPC request', icon: 'grpc', tone: 'var(--v-GRPC)' },
  database: { short: 'Database', label: 'New database query', icon: 'database', tone: 'var(--v-SQL)' },
  datafile: { short: 'Data file', label: 'New data file query', icon: 'table', tone: 'var(--v-CSV)' },
  flow: { short: 'Flow', label: 'New flow', icon: 'flow', tone: 'var(--v-FLOW)' },
}

export type Kind = keyof typeof KINDS

export type Tile = (typeof KINDS)[Kind] & { kind: Kind; run: () => void }

/** One set of tiles, named for where its tiles make things. A row with two sets has a switch between them. */
export interface TileSet {
  name: string
  tiles: Tile[]
}

export const tile = (kind: Kind, run: () => void): Tile => ({ ...KINDS[kind], kind, run })

// The window's icons: stroke paths on a 24x24 grid, drawn here so it needs no icon font.

export const ICONS: Record<string, string> = {
  import: 'M12 3v12 M7 10l5 5 5-5 M4 20h16',
  folder: 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z',
  key: 'M15 7a4 4 0 1 1-3.5 6L4 20.5V17h3v-3h3l1.5-1.5A4 4 0 0 1 15 7z M16 9h.01',
  clock: 'M12 7v5l3 2 M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0z',
  // A filled dot inside a ring: the mark of a recording.
  record: 'M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0z M15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0z',
  replay: 'M5 12a7 7 0 0 1 12-5l3 3 M20 4v6h-6 M19 12a7 7 0 0 1-12 5l-3-3 M4 20v-6h6',
  blueprint: 'M4 4h7v7H4z M13 4h7v4h-7z M13 10h7v10h-7z M4 13h7v7H4z',
  settings:
    'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3h0a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5h0a1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8v0a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z',
  plus: 'M12 5v14 M5 12h14',
  // Six dots: the handle a row is dragged by.
  grip: 'M8 6a1 1 0 1 0 2 0a1 1 0 1 0-2 0 M14 6a1 1 0 1 0 2 0a1 1 0 1 0-2 0 M8 12a1 1 0 1 0 2 0a1 1 0 1 0-2 0 M14 12a1 1 0 1 0 2 0a1 1 0 1 0-2 0 M8 18a1 1 0 1 0 2 0a1 1 0 1 0-2 0 M14 18a1 1 0 1 0 2 0a1 1 0 1 0-2 0',
  chevd: 'M6 9l6 6 6-6',
  chevr: 'M9 6l6 6-6 6',
  chevu: 'M6 15l6-6 6 6',
  up: 'M12 19V5 M6 11l6-6 6 6',
  down: 'M12 5v14 M6 13l6 6 6-6',
  search: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14z M20 20l-4-4',
  checks: 'M9 11l3 3 8-8 M20 12v7a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9',
  trash: 'M4 7h16 M9 7V4h6v3 M6 7l1 13h10l1-13 M10 11v6 M14 11v6',
  params: 'M9.5 4L7.5 20M16.5 4l-2 16M4 9h16M3.5 15h16',
  headers: 'M7 3h7l4 4v14H7z M14 3v4h4 M9.5 12h5 M9.5 16h5',
  body: 'M9 4C7 4 7 6 7 8s0 3-3 4c3 1 3 2 3 4s0 4 2 4 M15 4c2 0 2 2 2 4s0 3 3 4c-3 1-3 2-3 4s0 4-2 4',
  auth: 'M12 3l7 3v5c0 5-3 8-7 10-4-2-7-5-7-10V6z',
  hooks: 'M10 14a4 4 0 0 0 6 0l3-3a4 4 0 0 0-6-6l-1 1 M14 10a4 4 0 0 0-6 0l-3 3a4 4 0 0 0 6 6l1-1',
  docs: 'M5 4h10a3 3 0 0 1 3 3v13H8a3 3 0 0 1-3-3z M8 4v16 M11 9h4',
  schema: 'M4 6h6 M7 12h8 M7 18h8 M4 6v12 M4 12h3 M4 18h3',
  stream: 'M12 3v10 M8 10l4 4 4-4 M8 16l4 4 4-4',
  proto: 'M7 3h7l4 4v14H7z M14 3v4h4 M11 12l-2 2 2 2 M14 12l2 2-2 2',
  binding: 'M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1 M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1',
  code: 'M8 7l-5 5 5 5 M16 7l5 5-5 5',
  // A page with its corner turned and angle brackets on it: the snippet of a request, as code to run elsewhere.
  codefile: 'M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z M14 3v5h5 M10 12l-2 2 2 2 M14 12l2 2-2 2',
  // A heartbeat line: is it alive. The check of a connection.
  pulse: 'M3 12h4l3 7 4-14 3 7h4',
  ledger: 'M5 4h13a1 1 0 0 1 1 1v15H6a1 1 0 0 1-1-1z M5 16h14 M9 8h6',
  bell: 'M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9 M13.7 21a2 2 0 0 1-3.4 0',
  // A light bulb: a suggestion, such as the chain Flowi works out for a request.
  bulb: 'M9 18h6 M10 21h4 M12 3a6 6 0 0 0-3.5 10.9c.9.7 1.5 1.6 1.5 2.6V17h4v-.5c0-1 .6-1.9 1.5-2.6A6 6 0 0 0 12 3z',
  // The top and foot of a globe with "www" between: an HTTP request (the globe on its own is the connections).
  www: 'M19.5 7a9 9 0 0 0-15 0 M4.5 17a9 9 0 0 0 15 0 M2 10l1 4 1.5-4 1.5 4 1-4 M9.5 10l1 4 1.5-4 1.5 4 1-4 M17 10l1 4 1.5-4 1.5 4 1-4',
  cookie: 'M20 12a8 8 0 1 1-8-8 3 3 0 0 0 4 4 3 3 0 0 0 4 4z M9 10h.01 M13 14h.01 M9 15h.01',
  usedby: 'M4 12h6 M14 6h6 M14 18h6 M10 12l4-6 M10 12l4 6',
  list: 'M8 6h12 M8 12h12 M8 18h12 M4 6h.01 M4 12h.01 M4 18h.01',
  send: 'M22 2L11 13 M22 2l-7 20-4-9-9-4z',
  // The kinds of gRPC call: an arrow up for what is sent, down for what comes back, doubled when it streams.
  'rpc-unary': 'M8 20V5 M5 8l3-3 3 3 M16 4v15 M13 16l3 3 3-3',
  'rpc-server': 'M8 20V5 M5 8l3-3 3 3 M16 4v10 M13 11l3 3 3-3 M13 16l3 3 3-3',
  'rpc-client': 'M8 20V5 M5 8l3-3 3 3 M5 13l3-3 3 3 M16 4v15 M13 16l3 3 3-3',
  'rpc-bidi': 'M8 20V5 M5 8l3-3 3 3 M5 13l3-3 3 3 M16 4v10 M13 11l3 3 3-3 M13 16l3 3 3-3',
  refresh: 'M20 12a8 8 0 1 1-2.3-5.7 M20 4v5h-5',
  save: 'M5 3h11l4 4v13a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1z M8 3v5h7V3 M7 21v-7h10v7',
  home: 'M3 11l9-8 9 8 M5 9.5V20h5v-6h4v6h5V9.5',
  trace: 'M4 6h9 M8 12h12 M6 18h8',
  chart: 'M4 20V10 M10 20V4 M16 20v-7 M21 20H3',
  extract: 'M4 4h10v6 M4 4v16h10 M11 15h10 M17 11l4 4-4 4',
  assert: 'M9 11l3 3 8-8 M20 12v7a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9',
  variables:
    'M8 4c-2 0-3 1-3 3v3l-2 2 2 2v3c0 2 1 3 3 3 M16 4c2 0 3 1 3 3v3l2 2-2 2v3c0 2-1 3-3 3 M10 9l4 6 M14 9l-4 6',
  palette:
    'M12 3a9 9 0 1 0 0 18c1.5 0 2-1 1.5-2s0-2 1.5-2h2a4 4 0 0 0 4-4C21 6 17 3 12 3z M7.5 11h.01 M10 7.5h.01 M14.5 7.5h.01',
  copy: 'M9 9h11v11H9z M5 15V4h11',
  skip: 'M5 5l10 7-10 7z M19 5v14',
  play: 'M7 4l12 8-12 8z',
  pause: 'M8 5v14 M16 5v14',
  breakpoint: 'M12 7a5 5 0 1 0 0 10 5 5 0 0 0 0-10z M12 3v2 M12 19v2 M3 12h2 M19 12h2',
  notsent: 'M21 4L3 11l7 2.5L12.5 21z M10 13.5l4.5-4.5 M3 17h3 M3 21h6',
  // What the step kinds and the controls used to share: each has its own now.
  stop: 'M6 6h12v12H6z',
  close: 'M6 6l12 12 M18 6L6 18',
  check: 'M5 12.5l4.5 4.5L19 7',
  // The tick and the cross of a step's mark: smaller than check and close, so they sit in a ring with room round them.
  tick: 'M7 12.5l3.3 3.3L17 8.8',
  cross: 'M8.5 8.5l7 7 M15.5 8.5l-7 7',
  more: 'M4 12a1 1 0 1 0 2 0a1 1 0 1 0-2 0 M11 12a1 1 0 1 0 2 0a1 1 0 1 0-2 0 M18 12a1 1 0 1 0 2 0a1 1 0 1 0-2 0',
  graphql: 'M12 3l8 4.6v8.8L12 21l-8-4.6V7.6z M12 3l8 13.4H4z',
  grpc: 'M4 8h13 M13 4l4 4-4 4 M20 16H7 M11 12l-4 4 4 4',
  message: 'M4 5h16v11H9l-5 4z M8 9h8 M8 12h5',
  link: 'M9 17H7a5 5 0 0 1 0-10h2 M15 7h2a5 5 0 0 1 0 10h-2 M8 12h8',
  database: 'M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3z M4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6 M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3',
  table: 'M4 5h16v14H4z M4 10h16 M4 15h16 M10 5v14',
  globe: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18z M3 12h18 M12 3c3 3 3 15 0 18 M12 3c-3 3-3 15 0 18',
  hook: 'M12 3v11a4 4 0 0 1-8 0v-1 M2 11l2 2 2-2 M9 5h6',
  repeat: 'M17 2l4 4-4 4 M3 11V9a3 3 0 0 1 3-3h15 M7 22l-4-4 4-4 M21 13v2a3 3 0 0 1-3 3H3',
  'skip-next': 'M4 5l9 7-9 7z M15 5l8 7-8 7z',
  loop: 'M17 2l4 4-4 4 M3 11V9a3 3 0 0 1 3-3h15 M7 22l-4-4 4-4 M21 13v2a3 3 0 0 1-3 3H3 M11 10h1v4',
  note: 'M5 4h14v11l-5 5H5z M14 20v-5h5 M8 9h8',
  log: 'M6 3h12v18H6z M9 8h6 M9 12h6 M9 16h3',
  flow: 'M4 4h6v6H4z M14 14h6v6h-6z M10 7h4a3 3 0 0 1 3 3v4',
  info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18z M12 11v5 M12 8h.01',
  open: 'M14 4h6v6 M20 4l-9 9 M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5',
  // The two ways a step's arrows are drawn (the card toolbar's arrows tool shows the one in use).
  elbow: 'M3 7h6a3 3 0 0 1 3 3v4a3 3 0 0 0 3 3h3 M18 14l3 3-3 3',
  curve: 'M3 7c7 0 7 10 14 10 M17 14l3 3-3 3',
  undo: 'M9 14L4 9l5-5 M4 9h10a6 6 0 0 1 0 12h-3',
  redo: 'M15 14l5-5-5-5 M20 9H10a6 6 0 0 0 0 12h3',
  // The development statuses (model.StatusIcons): each its own shape, so a status is never told by colour alone.
  planning: 'M9 4h6v3H9z M7 5H6a1 1 0 0 0-1 1v14a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V6a1 1 0 0 0-1-1h-1 M9 12h6 M9 16h4',
  eye: 'M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z',
  flask: 'M9 3h6 M10 3v6L5 19a1.5 1.5 0 0 0 1.3 2h11.4A1.5 1.5 0 0 0 19 19l-5-10V3 M7.5 15h9',
  // Production's icon: a shield with a tick (it was a rocket, whose outline was misread). The rocket is gone from the offered icons.
  shield: 'M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6z M9 12l2 2 4-4',
  seal: 'M12 3l8 3v6c0 5-4 8-8 9-4-1-8-4-8-9V6z', // a plain shield: a kind of sign-in
  keyround: 'M14 10a4 4 0 1 1-4-4 4 4 0 0 1 4 4M13 13l7 7m-3-3l2-2', // a key with a round bow
  flag: 'M5 21V4 M5 4h11l-2 4 2 4H5',
  // One way in, two ways out, left to right like a flow: what an outcome is (the arrows a step can leave by).
  // Before: two arrowheads on a stem, which read as a pair of horns.
  outcome: 'M3 12h5 M8 12c4 0 4-6 8-6h3 M8 12c4 0 4 6 8 6h3 M17 3l3 3-3 3 M17 15l3 3-3 3',
  // A push-pin: what is pinned (an environment kept as a collection's default).
  pin: 'M9 4h6 M10 4v6l-3 4h10l-3-4V4 M12 14v6',
  // Two columns side by side: what is compared.
  compare: 'M4 5h6v14H4z M14 5h6v14h-6z',
  star: 'M12 3l2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1L3.2 9.5l6.1-.9z',
  bug: 'M9 7a3 3 0 0 1 6 0 M8 9h8v5a4 4 0 0 1-8 0z M12 9v9 M4 11l4 1 M20 11l-4 1 M4 19l4-2 M20 19l-4-2 M3 15h5 M16 15h5',
  bolt: 'M13 2L4 14h7l-1 8 9-12h-7z',
  lock: 'M6 11h12v9H6z M8 11V8a4 4 0 0 1 8 0v3 M12 15v2',
  archive: 'M3 5h18v4H3z M5 9v10h14V9 M10 13h4',
  bookmark: 'M7 3h10v18l-5-4-5 4z',
  alert: 'M12 3l10 18H2z M12 10v5 M12 18h.01',
  // The four ways a body starts: braces (JSON), rows (a form), a letter (text), an arrow into a tray (a file).
  json: 'M9 4c-3 0-3 2-3 4s0 3-2 4c2 1 2 2 2 4s0 4 3 4 M15 4c3 0 3 2 3 4s0 3 2 4c-2 1-2 2-2 4s0 4-3 4',
  form: 'M4 6h16 M4 12h16 M4 18h10',
  text: 'M5 6h14 M12 6v13 M9 19h6',
  upload: 'M12 15V4 M7 9l5-5 5 5 M5 15v5h14v-5',
  // The window with its left strip marked: the sidebar, to fold or unfold.
  sidebar: 'M4 5h16v14H4z M9 5v14',
  // The window split into two side by side, or one above the other: where the response goes in a request.
  layoutside: 'M4 5h16v14H4z M12 5v14',
  layoutstack: 'M4 5h16v14H4z M4 12h16',
  // The window with a drawer at its foot: the footer's panels (details, log, problems, history, activity).
  panel: 'M4 5h16v14H4z M4 14h16 M9 17h6',
  // The sidebar's tree view (its list view is `list`).
  tree: 'M4 5h5 M7 5v14 M7 12h5 M7 19h5 M15 9h5 M15 12h5 M15 19h5',
  tag: 'M3 12V4h8l10 10-8 8z M7.5 8h.01',
  filter: 'M3 5h18l-7 8v6l-4 2v-8z',
  // Sheets on top of each other: a flow that creates things, a sign-in flow, a group.
  layers: 'M12 3l9 5-9 5-9-5z M3 13l9 5 9-5',
  file: 'M7 3h7l5 5v13H7z M14 3v5h5',
  // A speech bubble: a chat service a report is sent to.
  chat: 'M4 5h16v11H9l-5 4z',
}

/** What an unknown name draws: a dot, so a typo shows up as a dot and not as nothing. */
export const FALLBACK_ICON = 'M12 12h.01'

/** The path of icon `name`, or the dot when there is no such icon. */
export function iconPath(name: string): string {
  return ICONS[name] ?? FALLBACK_ICON
}

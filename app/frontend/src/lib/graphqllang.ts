// GraphQL for the code editor and the read-only views: a small stream tokenizer, like the SQL one, so the window needs
// no language package for it. Keywords, directives, $variables, argument and alias names, strings (block strings
// too), numbers and # comments get their own colours; it does not check anything (the query box says what is wrong).
// Before: the query box was plain grey text.
import { StreamLanguage, type StringStream } from '@codemirror/language'
import { tags } from '@lezer/highlight'

interface State {
  inBlockString: boolean
}

const keywords = new Set('query mutation subscription fragment on true false null'.split(' '))

function token(stream: StringStream, state: State): string | null {
  if (state.inBlockString) return blockString(stream, state)
  if (stream.eatSpace()) return null
  if (stream.eat('#')) {
    stream.skipToEnd()
    return 'comment'
  }
  if (stream.match('"""')) {
    state.inBlockString = true
    return blockString(stream, state)
  }
  if (stream.peek() === '"') return string(stream)
  if (stream.match(/^-?\d+(\.\d+)?([eE][+-]?\d+)?/)) return 'number'
  if (stream.match(/^\$[A-Za-z_]\w*/)) return 'placeholder'
  if (stream.match(/^@[A-Za-z_]\w*/)) return 'directive'
  if (stream.match(/^\.\.\./) || stream.match(/^[{}()[\]:=!|&,]/)) return 'punct'
  if (stream.match(/^[A-Za-z_]\w*/)) {
    if (keywords.has(stream.current())) return 'keyword'
    return stream.match(/^\s*:/, false) ? 'name' : null // an alias, an argument or an object field
  }
  stream.next()
  return null
}

// Reads to the end of the string; one that is not closed runs to the end of the line.
function string(stream: StringStream): string {
  stream.next()
  while (!stream.eol()) {
    const c = stream.next()
    if (c === '\\') stream.next()
    else if (c === '"') break
  }
  return 'string'
}

// Reads to the end of the block string, or of the line when it goes on.
function blockString(stream: StringStream, state: State): string {
  const rest = stream.string.slice(stream.pos)
  const at = rest.indexOf('"""')
  if (at < 0) stream.skipToEnd()
  else {
    stream.pos += at + 3
    state.inBlockString = false
  }
  return 'string'
}

export const graphqlLanguage = StreamLanguage.define<State>({
  name: 'graphql',
  startState: () => ({ inBlockString: false }),
  copyState: (s) => ({ ...s }),
  token,
  // The names map onto the tags the theme colours (app.css): argument names as keys, variables as numbers.
  tokenTable: {
    keyword: tags.keyword,
    directive: tags.keyword,
    string: tags.string,
    name: tags.propertyName,
    placeholder: tags.number,
    number: tags.number,
    punct: tags.punctuation,
    comment: tags.comment,
  },
})

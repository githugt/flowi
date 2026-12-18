// What an HTTP status says, in plain words, for the tooltip of the status chip.

const MEANING: Record<number, string> = {
  100: 'The server got the start of the request and is waiting for the rest.',
  101: 'The server is switching to the protocol you asked for.',
  200: 'The server answered and sent what you asked for.',
  201: 'The server made the new resource.',
  202: 'The server accepted the request and will do the work later.',
  204: 'It worked, and there is no body to send back.',
  206: 'The server sent the part of the body that you asked for.',
  301: 'The address has moved for good: use the new one.',
  302: 'The address is somewhere else for now.',
  303: 'The result is at another address: fetch it with GET.',
  304: 'Nothing changed since the copy you hold.',
  307: 'The address is somewhere else for now: send the same request there.',
  308: 'The address has moved for good: send the same request there.',
  400: 'The server could not understand the request.',
  401: 'The server wants you to sign in first.',
  403: 'The server knows who you are and still says no.',
  404: 'Nothing is at this address.',
  405: 'This address does not accept that method.',
  406: 'The server cannot answer in any of the formats you accept.',
  408: 'The server gave up waiting for the request.',
  409: 'The request clashes with the current state of the resource.',
  410: 'This resource was here and is gone for good.',
  413: 'The request body is too big for the server.',
  415: 'The server does not accept the format of the body.',
  422: 'The server understood the request, and the values in it are not acceptable.',
  429: 'Too many requests: the server asks you to slow down.',
  500: 'Something went wrong inside the server.',
  501: 'The server does not do what was asked.',
  502: 'A server in between got a bad answer from the one behind it.',
  503: 'The server cannot take requests right now.',
  504: 'A server in between gave up waiting for the one behind it.',
}

/** A sentence for the status, or the class of it ("The request went through.") when the code is not one of the common ones; "" for no status. */
export function statusMeaning(code: number | string | undefined): string {
  const n = typeof code === 'number' ? code : parseInt(String(code ?? ''), 10)
  if (Number.isNaN(n) || n <= 0) return ''
  if (MEANING[n]) return MEANING[n]
  if (n >= 500) return 'The server failed to do what was asked.'
  if (n >= 400) return 'The server turned the request down.'
  if (n >= 300) return 'The answer points somewhere else.'
  if (n >= 200) return 'The request went through.'
  return 'An interim answer: more follows.'
}

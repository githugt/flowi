import type { CodeLang } from './highlight'

/**
 * The language a snippet of this format is coloured as. The generated code of a few formats is a script or a file; every other
 * format is a command-line tool (curl, grpcurl, psql, kcat, aws …), so a tool Flowi learns later is coloured as a command line
 * without being listed here.
 */
export function snippetLang(format: string): CodeLang {
  switch (format) {
    case 'fetch':
      return 'javascript'
    case 'python':
      return 'python'
    case 'powershell':
      return 'powershell'
    case 'http':
      return 'http'
    default:
      return 'shell'
  }
}

// What the rows box of a matrix says about the text in it while it is typed. Go reads the CSV when it runs and says
// what is wrong with it; this only counts the lines and names the first one's columns.

const lines = (text: string) => text.split('\n').filter((l) => l.trim())

export const dataColumns = (text: string): string[] =>
  (lines(text)[0] ?? '').split(',').map((c) => c.trim().replace(/^"|"$/g, '')).filter(Boolean)

export const dataRows = (text: string): number => Math.max(lines(text).length - 1, 0)

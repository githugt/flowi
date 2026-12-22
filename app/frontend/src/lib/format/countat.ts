/** A figure with its unit part of the way up from zero: "142ms" at 0.5 is "71ms". It keeps the decimals it was written with. */
export function countAt(text: string, at: number): string {
  const m = /^(\d+(?:\.(\d+))?)( ?(?:µs|ms|s))$/.exec(text)
  if (!m || at >= 1) return text
  return (Number(m[1]) * Math.max(0, at)).toFixed(m[2]?.length ?? 0) + m[3]
}

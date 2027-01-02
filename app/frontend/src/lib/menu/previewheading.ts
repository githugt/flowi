const HEADINGS: Record<string, string> = {
  request: 'Request',
  flow: 'Steps',
  schedule: 'Schedule',
  notebook: 'Notebook',
  environment: 'Environment',
  variable: 'Variable',
  auth: 'Authentication',
}

// The heading over a search result's fields. Before: everything but a flow and a schedule was headed "Request".
export function fieldsHeading(kind: string): string {
  return HEADINGS[kind] ?? 'Details'
}

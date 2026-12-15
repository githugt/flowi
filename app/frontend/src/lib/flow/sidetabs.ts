import type { TabItem } from '../../components/ui/Tabs.svelte'

/**
 * The tabs of the flow's side panel. Settings is always there: with Edit off it still shows the selected step's fields,
 * which then cannot be changed (the panel passes readonly to the Inspector).
 * Before: with Edit off the Settings tab was left out, so a step could not be looked at without turning Edit on.
 */
export function settingsTabs(): TabItem[] {
  return [
    { id: 'settings', label: 'Settings' },
    { id: 'data', label: 'Data' },
    { id: 'runs', label: 'Runs' },
  ]
}

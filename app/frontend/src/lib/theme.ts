// The themes that sit on a light background. app.css styles them through color-scheme and light-dark() instead of listing
// each name again; today app.css reads the colour-scheme each light theme sets (light-dark()), and data-mode is only a hook.
const LIGHT_THEMES = ['light', 'flowi-light', 'solarized-light', 'anuppuccin-light']

/** Whether a named theme is a light or a dark one. */
export function themeMode(theme: string): 'light' | 'dark' {
  return LIGHT_THEMES.includes(theme) ? 'light' : 'dark'
}

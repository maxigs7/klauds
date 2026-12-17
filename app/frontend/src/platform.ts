export const isMac = navigator.userAgent.includes('Mac')

/** A shortcut as this OS writes it. */
export const shortcut = (key: string) => (isMac ? `⌘${key}` : `Ctrl+${key}`)

/** The key of a Cmd (macOS) or Ctrl shortcut, or null when the event is not one. */
export const shortcutKey = (event: KeyboardEvent) =>
  (isMac ? event.metaKey : event.ctrlKey) && !event.altKey && !event.shiftKey && !event.repeat ? event.key : null

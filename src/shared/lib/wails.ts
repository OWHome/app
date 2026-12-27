// Wails exposes only the native command dispatcher on Windows and Linux.
type Host = { Send: (intent: string) => Promise<{ error?: string }> }
export function wailsHost(): Host | undefined {
  if (typeof window === 'undefined') return
  return (window as Window & { go?: { main?: { Bridge?: Host } } }).go?.main?.Bridge
}

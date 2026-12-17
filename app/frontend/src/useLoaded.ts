import { useEffect, useState } from 'react'
import { errorText } from './format'

/** What `load` returns, read again when `deps` change; the last result stays until the new one comes. */
export function useLoaded<T>(load: () => Promise<T>, deps: readonly unknown[]) {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState('')
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let current = true
    load()
      .then((d) => {
        if (!current) return
        setData(d)
        setError('')
      })
      .catch((e: unknown) => {
        if (current) setError(errorText(e))
      })
    return () => {
      current = false
    }
  }, [...deps, attempt])

  return { data, error, retry: () => setAttempt((n) => n + 1) }
}

import { useEffect, useState } from 'react'

type Health =
  | { status: 'Checking' }
  | { status: 'Online'; checkedAt: Date; elapsed: number }
  | { status: 'Unreachable'; checkedAt: Date }

export function useHealth() {
  const [health, setHealth] = useState<Health>({ status: 'Checking' })
  const [revision, setRevision] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    const timer = window.setTimeout(() => controller.abort(), 5000)
    let active = true

    async function check() {
      const start = performance.now()
      try {
        const response = await fetch('/api/health', {
          cache: 'no-store',
          signal: controller.signal,
        })
        if (!response.ok || (await response.json())?.status !== 'ok') {
          throw new Error('Unexpected health response')
        }
        if (active) {
          setHealth({
            status: 'Online',
            checkedAt: new Date(),
            elapsed: Math.round(performance.now() - start),
          })
        }
      } catch {
        if (active) setHealth({ status: 'Unreachable', checkedAt: new Date() })
      } finally {
        window.clearTimeout(timer)
      }
    }

    void check()
    return () => {
      active = false
      window.clearTimeout(timer)
      controller.abort()
    }
  }, [revision])

  function refresh() {
    setHealth({ status: 'Checking' })
    setRevision(value => value + 1)
  }

  return { health, refresh, revision }
}

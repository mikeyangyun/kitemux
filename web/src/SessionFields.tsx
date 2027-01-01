import { useState } from 'react'
import type { Host } from './workspaceApi'

export function SessionFields({ hosts }: { hosts: Host[] }) {
  const [alias, setAlias] = useState(hosts[0]?.alias ?? '')
  const [directory, setDirectory] = useState(hosts[0]?.directory ?? '')

  return (
    <>
      <label>Host
        <select name="host" required value={alias} onChange={event => {
          const next = event.target.value
          setAlias(next)
          setDirectory(hosts.find(host => host.alias === next)?.directory ?? '')
        }}>
          {hosts.map(host => (
            <option key={host.alias} value={host.alias}>
              {host.label ? host.label + ' · ' + host.alias : host.alias}
            </option>
          ))}
        </select>
      </label>
      <label>Session name
        <input name="name" required maxLength={48} pattern="[a-z0-9][a-z0-9_\-]{0,47}"
          placeholder="my-project" autoCapitalize="none" autoComplete="off" spellCheck={false} />
      </label>
      <small>Use a new name with lowercase letters, numbers, hyphens or underscores. Start with a letter or number.</small>
      <label>Working directory
        <input name="directory" value={directory} onChange={event => setDirectory(event.target.value)}
          placeholder="Remote home" autoCapitalize="none" spellCheck={false} autoComplete="off" />
      </label>
      <small>Use an existing absolute path on the selected host. Clear the field to start in its home directory.</small>
    </>
  )
}

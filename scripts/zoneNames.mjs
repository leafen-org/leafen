import { readdirSync } from 'node:fs'

const zoneRoot = '/usr/share/zoneinfo'

/** The time zones the system's data names, aliases among them, that this Node's Intl knows. */
export function zoneNames() {
  return readdirSync(zoneRoot, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile() || entry.isSymbolicLink())
    .map((entry) => `${entry.parentPath.slice(zoneRoot.length + 1)}/${entry.name}`.replace(/^\//, ''))
    .filter((name) => /^[A-Z][A-Za-z0-9_+-]*(\/[A-Za-z0-9_+-]+)*$/.test(name) && !/^(posix|right)\//.test(name) && name !== 'Factory')
    .filter((name) => {
      try {
        new Intl.DateTimeFormat('en-US', { timeZone: name })
        return true
      } catch {
        return false
      }
    })
    .sort()
}

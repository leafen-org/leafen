// Whether node was started on this module itself, rather than on one that
// imports it: `if (runDirectly(import.meta.url)) …`. The two names of a file
// are compared as the file they are, since node gives a module's own address
// with every link followed and every space written %20, and the path it was
// started with as it was typed — compared as text, a script started through a
// linked folder took itself for imported and ended well with nothing done.
import { existsSync, realpathSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

export function runDirectly(moduleURL) {
  const started = process.argv[1]
  return Boolean(started) && existsSync(started) && realpathSync(started) === realpathSync(fileURLToPath(moduleURL))
}

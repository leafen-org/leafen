const listeners = new Set<(ids: readonly string[]) => void>();

/**
 * Properties a ⌘⇧Z made again. A row page showing them opens the first's
 * menu at its name, on a row page and in a side peek alike; a table's
 * header opens nothing.
 */
export function noteRowPropertiesRedone(ids: readonly string[]) {
  if (ids.length) for (const listener of listeners) listener(ids);
}

export function listenForRowPropertiesRedone(listener: (ids: readonly string[]) => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

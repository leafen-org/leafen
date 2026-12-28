/** Writes in the cell chosen, or does with it what a key does; false where that isn't known to have been done in its place. */
export function writeInSheet(control: { execute: (command: string, params?: object) => Promise<unknown>; request: (method: string, params?: object) => Promise<unknown>; uiInspect: () => Promise<unknown> },
  one: string | { key: string; shiftKey: boolean }): Promise<boolean>;

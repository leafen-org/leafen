// Which line of a list under a field is chosen. As the list comes its first is,
// lit softly: Enter picks it. An arrow or the pointer then lights the line it
// is on — the first arrow down the first line itself, so nobody goes past it.

export type Chosen = { at: number; lit: boolean };

/** A list just come, or its words changed. */
export const FRESH: Chosen = { at: 0, lit: false };

/** The line an arrow goes to, round from one end to the other. */
export function stepped(now: Chosen, step: 1 | -1, count: number): Chosen {
  if (!now.lit) return { at: step > 0 ? 0 : count - 1, lit: true };
  return { at: (now.at + step + count) % count, lit: true };
}

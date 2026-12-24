// How often this browser's person puts each emoji in, for the row of them at the foot of the emoji window.
const at = "leafen:office:emojiUses";
/** No more are remembered: the least put in goes first. */
const kept = 60;
/** What stands in the row before any is put in, and beside the few that are. */
const usual = ["👍", "🙏", "👏", "😊", "😂", "❤️", "🎉", "✅", "⭐"];

export function emojiUses(): Record<string, number> {
  try {
    const read = JSON.parse(window.localStorage.getItem(at) ?? "{}") as unknown;
    return read && typeof read === "object" && !Array.isArray(read) ? Object.fromEntries(Object.entries(read).filter(([, times]) => typeof times === "number")) : {};
  } catch {
    return {};
  }
}

/** The `many` put in most, the most first, then the usual ones. */
export const emojiMost = (uses: Record<string, number>, many: number): string[] =>
  [...new Set([...Object.keys(uses).sort((one, other) => uses[other] - uses[one]), ...usual])].slice(0, many);

export function emojiPut(emoji: string): void {
  const uses = emojiUses();
  // Later among as many, it stands before them.
  const { [emoji]: times = 0, ...others } = uses;
  const next = Object.entries({ [emoji]: times + 1, ...others }).sort(([, one], [, other]) => other - one).slice(0, kept);
  try {
    window.localStorage.setItem(at, JSON.stringify(Object.fromEntries(next)));
  } catch {
    // A browser that keeps nothing shows the usual ones.
  }
}

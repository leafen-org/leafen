import { pageLeaving } from "./pageLeaving";

/*
 * Letters an input method still makes in a field wait there for it to end them (fieldKeyBoundary.ts): half a syllable is
 * nobody's word yet, and saved, it would be read by others and set off a database's automations. The page going — closed,
 * reloaded, left for another address, updated by its browser — or hidden, as a phone's app put away is, may be the last
 * the field hears: no end comes then, and the word's last syllable was gone (2026-12-29: "하늘" typed in a value came
 * back as "하"; Korean's last syllable is always one still being made). So what stands in the field goes then as it is.
 */
const making = new Set<() => void>();
let listening = false;

function giveAll() { for (const give of [...making]) give(); }

// Heard at the window ahead of what sends the values typed and held (typedWrites.ts), which then sends these with them.
function listen() {
  if (listening || typeof window === "undefined") return;
  listening = true;
  window.addEventListener("pagehide", giveAll, true);
  window.addEventListener("visibilitychange", () => { if (document.hidden) giveAll(); }, true);
}

/** Whether what a field holds goes as it stands, letters still being made too: the page is going, or hidden. */
export const composedWordsGoNow = () => pageLeaving() || (typeof document !== "undefined" && document.hidden);

/**
 * What a field does with the letters an input method makes in it as the page goes or is hidden: `give` gives its owner the
 * field's words as they stand. Asked for (`made`) while letters are being made, called off (`ended`) as they end.
 */
export function composedWordsGo(give: () => void) {
  return {
    made() { listen(); making.add(give); },
    ended() { making.delete(give); },
    give,
  };
}

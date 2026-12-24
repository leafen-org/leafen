// A caption track read as a transcript: its captions two by two, each pair a
// passage that begins when its first is shown.

export type Passage = { at: number; text: string };

/** How many captions a passage takes. */
const TOGETHER = 2;

const named: Record<string, string> = { amp: "&", lt: "<", gt: ">", nbsp: " ", quot: '"', apos: "'", lrm: "‎", rlm: "‏" };

/** A caption's words without the marks WebVTT gives them: who says it, how it is set. */
const wordsOf = (text: string) =>
  text.replace(/<[^>]*>/g, "").replace(/&(#x?[\da-f]+|\w+);/gi, (whole, name: string) => {
    if (name[0] !== "#") return named[name.toLowerCase()] ?? whole;
    const code = /^#x/i.test(name) ? parseInt(name.slice(2), 16) : parseInt(name.slice(1), 10);
    return code > 0 && code <= 0x10ffff ? String.fromCodePoint(code) : whole;
  });

/** A time as WebVTT writes it, "01:02:03.400" or "02:03.400", in seconds. */
const secondsOf = (stamp: string) => stamp.split(":").reduce((sum, part) => sum * 60 + Number(part), 0);

export function passagesOf(track: string): Passage[] {
  const captions: Passage[] = [];
  for (const block of track.replace(/\r\n?/g, "\n").split(/\n[ \t]*\n/)) {
    const lines = block.split("\n");
    const at = lines.findIndex((line) => line.includes("-->"));
    const stamp = lines[at]?.match(/(?:\d+:)?\d{2}:\d{2}\.\d{3}/)?.[0];
    const text = at < 0 ? "" : wordsOf(lines.slice(at + 1).join(" ")).replace(/\s+/g, " ").trim();
    if (stamp && text) captions.push({ at: secondsOf(stamp), text });
  }
  captions.sort((a, b) => a.at - b.at);
  const passages: Passage[] = [];
  for (let at = 0; at < captions.length; at += TOGETHER) {
    passages.push({ at: captions[at].at, text: captions.slice(at, at + TOGETHER).map((caption) => caption.text).join(" ") });
  }
  return passages;
}

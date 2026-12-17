// Bytes sent as what they hold apart from bytes the other side has: the form
// the drive gives a version in after another (versions.ts) and takes a save
// in over the version before it (wopi.ts), as a large file's versions hold
// nearly the same bytes — a document of pictures differs by its text. One
// line of JSON says the size and the parts in order — [0, from, length] a run
// of the bytes there already, [1, length] a run of new ones — and the new
// ones follow it, one after another (internal/drive/v3/differences.go).

import { entriesOf } from "./zip";

export const differenceType = "application/vnd.leafen.difference";

type Part = [0, number, number] | [1, number];

/** The bytes a difference makes of those it is from. */
export function joined(from: Uint8Array, difference: Uint8Array): Uint8Array {
  const end = difference.indexOf(10);
  const head = JSON.parse(new TextDecoder().decode(difference.subarray(0, end))) as { size: number; parts: Part[] };
  const bytes = new Uint8Array(head.size);
  let at = 0;
  let fresh = end + 1;
  for (const part of head.parts) {
    const run = part[0] === 0 ? from.subarray(part[1], part[1] + part[2]) : difference.subarray(fresh, fresh + part[1]);
    if (part[0] === 1) fresh += part[1];
    bytes.set(run, at);
    at += run.length;
  }
  if (at !== head.size || fresh !== difference.length) throw new Error("the version came broken off");
  return bytes;
}

// A file smaller than this is sent whole, and a run shorter than this isn't worth its part.
const wholeUnder = 1 << 20;
const runLeast = 4 << 10;

/** What `to` holds apart from `from`, or null where it is as well sent whole. */
export function differenceOf(from: Uint8Array, to: Uint8Array): Blob | null {
  if (to.length < wholeUnder || from.length < wholeUnder) return null;
  const parts: Part[] = [];
  const fresh: Uint8Array[] = [];
  let sent = 0;
  let at = 0;
  const send = (end: number) => {
    if (end <= at) return;
    parts.push([1, end - at]);
    fresh.push(to.subarray(at, end));
    sent += end - at;
  };
  for (const [start, there, length] of sameRuns(from, to)) {
    send(start);
    parts.push([0, there, length]);
    at = start + length;
  }
  send(to.length);
  if (sent > to.length / 2) return null;
  return new Blob([`${JSON.stringify({ size: to.length, parts })}\n`, ...(fresh as BlobPart[])]);
}

/** Runs of `to` that `from` holds: [where in to, where in from, length], in to's order. */
function sameRuns(from: Uint8Array, to: Uint8Array): [number, number, number][] {
  const runs: [number, number, number][] = [];
  const before = entriesOf(from);
  const after = entriesOf(to);
  if (before && after) {
    // An Office or HWPX file is a ZIP: what an editor left alone — its
    // pictures, most of a large file — it writes as it was, only elsewhere.
    const known = new Map(before.map((entry) => [entry.name, entry]));
    for (const entry of after) {
      const was = known.get(entry.name);
      if (!was || was.length !== entry.length || was.crc !== entry.crc || entry.length < runLeast) continue;
      if (same(from, was.at, to, entry.at, entry.length)) runs.push([entry.at, was.at, entry.length]);
    }
    return runs.sort((one, other) => one[0] - other[0]);
  }
  // Any other file — an HWP, whose parts keep their places — by what stayed where it was.
  const least = Math.min(from.length, to.length);
  for (let at = 0; at + runLeast <= least; at += runLeast) {
    if (!same(from, at, to, at, runLeast)) continue;
    const last = runs.at(-1);
    if (last && last[0] + last[2] === at) last[2] += runLeast;
    else runs.push([at, at, runLeast]);
  }
  return runs;
}

// Compared four bytes at a time in buffers they are laid out alike in: a
// large file's pictures stand at any place in it.
const step = 1 << 18;
const one = new Uint8Array(step);
const other = new Uint8Array(step);
const oneWords = new Uint32Array(one.buffer);
const otherWords = new Uint32Array(other.buffer);

function same(from: Uint8Array, at: number, to: Uint8Array, there: number, length: number): boolean {
  for (let done = 0; done < length; done += step) {
    const size = Math.min(step, length - done);
    one.set(from.subarray(at + done, at + done + size));
    other.set(to.subarray(there + done, there + done + size));
    const words = size >> 2;
    for (let n = 0; n < words; n++) if (oneWords[n] !== otherWords[n]) return false;
    for (let n = words << 2; n < size; n++) if (one[n] !== other[n]) return false;
  }
  return true;
}

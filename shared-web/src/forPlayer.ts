// A player is given a file's own bytes and nothing else. The server keeps what would send a player elsewhere from every
// one that asks it (internal/servedfiles/elsewhere.go); a file whose bytes are here already — on its way up, kept for
// when there is no connection, read whole for its place in a page — comes to its player at an address of the page's own,
// which asks no server. So whoever gives a player such an address has it from here.
import { useEffect, useState } from "react";

/** An address with nothing to play at it: the player says that it can't play the file, as of any it can't. */
const NOTHING = "data:,";
/** How much of a file is read to tell what it is. */
const START = 1024;
/** A list of places to play from; and words alone, which no film and no sound begins with. */
const LIST = /^(?:\u00ef\u00bb\u00bf)?[\s\0]*#EXTM3U/iu;
const WORDS = /^[^\0-\x08\x0e-\x1a\x1c-\x1f]+$/u;
/** A film is boxes one after another: its header, and what in it names other films. More of them than this are gone over by nobody. */
const HEADER = "moov", OTHERS = "rmra", MOST_BOXES = 4096, BOXES_READ = 4096;

const read = async (bytes: Blob, from: number, length: number) => new DataView(await bytes.slice(from, from + length).arrayBuffer());

/** Where the first box of a kind holds what it holds, from one place in a film to another; null for none, "many" for more boxes than are gone over. */
async function box(bytes: Blob, kind: string, from: number, to: number): Promise<{ from: number; to: number } | null | "many"> {
  let part = new DataView(new ArrayBuffer(0)), at = 0;
  for (let boxes = 0; boxes < MOST_BOXES; boxes += 1) {
    if (from + 8 > to) return null;
    if (from < at || from + 16 > at + part.byteLength) [part, at] = [await read(bytes, from, BOXES_READ), from];
    const here = from - at;
    if (part.byteLength - here < 8) return null;
    let long = part.getUint32(here), holds = from + 8;
    if (long === 0) long = to - from;
    else if (long === 1 && part.byteLength - here >= 16) [long, holds] = [Number(part.getBigUint64(here + 8)), from + 16];
    if ([4, 5, 6, 7].every((letter) => part.getUint8(here + letter) === kind.charCodeAt(letter - 4))) return { from: holds, to: Math.min(Math.max(from + long, holds), to) };
    if (long < holds - from || long > to - from) return null;
    from += long;
  }
  return "many";
}

async function filmNamesAnother(bytes: Blob) {
  const header = await box(bytes, HEADER, 0, bytes.size);
  return header === "many" || (header !== null && (await box(bytes, OTHERS, header.from, header.to)) !== null);
}

/** What was told of the bytes, and of the addresses they are at. */
const ofBytes = new WeakMap<Blob, boolean>();
const told = new Map<string, string>();
const MOST = 200;

/** Whether a player given the bytes would go to other places for what to play, or have only words. */
export async function playsElsewhere(bytes: Blob): Promise<boolean> {
  const known = ofBytes.get(bytes);
  if (known !== undefined) return known;
  const start = String.fromCharCode(...new Uint8Array((await read(bytes, 0, START)).buffer));
  const elsewhere = LIST.test(start) || WORDS.test(start) || await filmNamesAnother(bytes);
  ofBytes.set(bytes, elsewhere);
  return elsewhere;
}

function tell(address: string, elsewhere: boolean) {
  const answer = elsewhere ? NOTHING : address;
  told.set(address, answer);
  for (const oldest of told.keys()) {
    if (told.size <= MOST) break;
    told.delete(oldest);
  }
  return answer;
}

/** An address of the page's own for bytes a player may be given: told of at once where they were looked at before. */
export function addressHere(bytes: Blob): string {
  const address = URL.createObjectURL(bytes), elsewhere = ofBytes.get(bytes);
  if (elsewhere === undefined) void playsElsewhere(bytes).then((is) => tell(address, is), () => undefined);
  else tell(address, elsewhere);
  return address;
}

const knownForPlayer = (address: string) => (address.startsWith("blob:") ? told.get(address) : address);

/** The address a player may have for the one given: itself, or for bytes here that would send it elsewhere one with nothing at it. */
export async function forPlayer(address: string): Promise<string> {
  // One let go of meanwhile is no address any more, and its player says so.
  return knownForPlayer(address) ?? tell(address, await fetch(address).then((answer) => answer.blob()).then(playsElsewhere).catch(() => false));
}

/** The same as a screen draws: "" till it is known, a moment later. */
export function useForPlayer(address: string): string {
  const [, setKnown] = useState("");
  const known = knownForPlayer(address);
  useEffect(() => {
    if (known !== undefined) return undefined;
    let here = true;
    void forPlayer(address).then(() => here && setKnown(address));
    return () => { here = false; };
  }, [address, known]);
  return known ?? "";
}

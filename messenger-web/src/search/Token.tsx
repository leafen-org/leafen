// A modifier in the search box and where it is said again: its mark, its name
// and what it names ("from:@Mo Member", "in:새-채널" beside a "#"), in one blue
// piece; the words around them as typed.
import * as I from "../icons";
import type { Word, Words } from "../words";
import { sectionSearched } from "../sectionNames";
import { pieces, sectionIn, shownValue, type Modifier, type Piece, type Saying } from "./query";
import { EmojiFace } from "../EmojiFace";

export type Named = Saying;

// The values said in the screen's words ("is:스레드"); the rest as typed.
const SAID: Record<string, Word> = {
  "is:thread": "searchSaidThread", "is:saved": "searchSaidSaved", "has:file": "searchSaidFile", "in:activity": "searchSaidActivity",
};

/** How a search's line is said to its reader: people and channels by name,
 * the values worded in the screen's language. */
export function sayingOf(t: Words, names: Record<string, string>, channel: (id: string) => string): Saying {
  return {
    names,
    channel,
    section: sectionSearched,
    said: (modifier, value) => {
      const word = SAID[`${modifier}:${value.toLowerCase()}`];
      return word ? t(word) : undefined;
    },
  };
}

export function ModifierMark({ modifier, size = 14 }: { modifier: Modifier; size?: number }) {
  if (modifier === "from" || modifier === "to" || modifier === "with") return <I.Person size={size} />;
  if (modifier === "in") return <I.Hash size={size} />;
  if (modifier === "type") return <I.Files size={size} />;
  if (modifier === "hasmy") return <I.Smile size={size} />;
  if (modifier === "has" || modifier === "is") return <I.Bubbles size={size} />;
  return <I.Calendar size={size} />;
}

/** One piece: a modifier blue with its mark (a channel's "#" the mark
 * alone), a word bold — or, as typed in the box (plain), as it is. */
export function Token({ piece, named, plain }: { piece: Piece; named: Named; plain?: boolean }) {
  if (!piece.modifier) return plain ? <span className="m-quick-word">{piece.raw}</span> : <strong>{piece.raw}</strong>;
  const emoji = /^:[^:]+:/.test(piece.value);
  return (
    <span className="m-search-token">
      {!plain && sectionIn(piece.value) ? <I.BulletList size={14} /> : <ModifierMark modifier={piece.modifier} />}
      <span>
        {piece.modifier}:<strong>{emoji ? <EmojiFace name={piece.value} /> : shownValue(piece.modifier, piece.value, { ...named, hash: false })}</strong>
      </span>
    </span>
  );
}

/** A whole line, its modifiers each a piece. */
export function Line({ line, named }: { line: string; named: Named }) {
  return (
    <span className="m-search-line">
      {pieces(line).map((piece, at) => (
        <Token key={at} piece={piece} named={named} />
      ))}
    </span>
  );
}

// A modifier in the search box and where it is said again, as Slack's: its
// mark, its name and what it names ("from:@Mo Member"), in one blue piece.
import * as I from "../icons";
import { pieces, shownValue, type Modifier, type Piece } from "./query";
import { EmojiFace } from "../EmojiFace";

export type Named = { names: Record<string, string>; channel: (id: string) => string };

export function ModifierMark({ modifier, size = 14 }: { modifier: Modifier; size?: number }) {
  if (modifier === "from" || modifier === "to" || modifier === "with") return <I.Person size={size} />;
  if (modifier === "in") return <I.Hash size={size} />;
  if (modifier === "type") return <I.Files size={size} />;
  if (modifier === "hasmy") return <I.Smile size={size} />;
  if (modifier === "has" || modifier === "is") return <I.Bubbles size={size} />;
  return <I.Calendar size={size} />;
}

export function Token({ piece, named }: { piece: Piece; named: Named }) {
  if (!piece.modifier) return <strong>{piece.raw}</strong>;
  const emoji = /^:[^:]+:/.test(piece.value);
  return (
    <span className="m-search-token">
      <ModifierMark modifier={piece.modifier} />
      <span>
        {piece.modifier}:<strong>{emoji ? <EmojiFace name={piece.value} /> : shownValue(piece.value, named.names, named.channel)}</strong>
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

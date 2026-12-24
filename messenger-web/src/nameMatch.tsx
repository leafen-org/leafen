// Where what is typed stands in a name, in the lists that find things by name.
import type { ReactNode } from "react";

/** What is typed to find someone or somewhere, in lower case: with "@" before it people alone are asked for, with "#"
 * channels — and groups of people, where one may write to them — alone, by the letters after it if there are any. */
export function sought(typed: string): { wanted: string; sign: "" | "@" | "#" } {
  const said = typed.trim().toLowerCase();
  const sign = said.startsWith("@") ? "@" : said.startsWith("#") ? "#" : "";
  return { wanted: said.slice(sign.length), sign };
}

/** Its start, a word's start in it, or inside it — the earlier, the higher it
 * ranks; -1 when it isn't there. */
export function rank(name: string, typed: string): number {
  const at = name.toLowerCase().indexOf(typed);
  if (at < 0) return -1;
  if (at === 0) return 0;
  return /[\s\-_,]/.test(name[at - 1]) ? 1 : 2;
}

/** A name with the typed letters bold where they stand in it. */
export function marked(name: string, typed: string): ReactNode {
  const at = typed ? name.toLowerCase().indexOf(typed) : -1;
  if (at < 0) return name;
  return (
    <>
      {name.slice(0, at)}
      <strong>{name.slice(at, at + typed.length)}</strong>
      {name.slice(at + typed.length)}
    </>
  );
}

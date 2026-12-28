// How the comments beside a document stand to the version of the file shown. One made on this version is about the part
// its anchor names, or its words where they are told by themselves: a document is laid out again wherever it is opened,
// and other fonts may stand in for its own there. One made on another version is about the words it was made on, wherever
// they are now (commentWords.ts); where they aren't, or it was on a part of a picture or a moment of a film, nothing is marked for it: what is there now is
// something else. It stays with the others and says it is of an earlier version, and what it was about.
import { useMemo, type RefObject } from "react";
import { QUOTED_MOST, readAnchor, type Picked, type Region } from "./commentParts";
import { useMovedWords, type Sought } from "./commentWords";
import type { PdfDocument } from "./pdfPages";

/** A comment, as far as where it stands is told by it. */
export type Placed = { id: string; anchor?: string; leafenRevisionId?: string; quotedFileContent?: { mimeType: string; value: string } };

export type Standing = {
  /** The part it is about, in the version shown; none of one on the whole file. */
  regions: Region[];
  /** Its words are still being looked for. */
  sought?: true;
  /** What it is about isn't in this version: the words it was made on, "" for none. */
  earlier?: string;
};

/** Answers how each comment, and the one being written ("draft"), stands to the version drawn. */
export function useStanding({ comments, draft, version, doc, words: worded, pdf, drawn, flowed = false }: {
  comments: Placed[]; draft: Picked | null; version: string | undefined; doc: RefObject<HTMLElement | null>;
  /** Its parts are picked by their words. */ words: boolean; pdf: PdfDocument | null; drawn: number;
  /** Its pages are laid out otherwise than where parts are picked: this version's too are found by their words. */ flowed?: boolean;
}): Map<string, Standing> {
  const all = useMemo(() => [
    ...comments.map((comment) => ({
      id: comment.id, regions: readAnchor(comment.anchor), here: comment.leafenRevisionId === version,
      words: comment.quotedFileContent?.mimeType === "text/plain" ? comment.quotedFileContent.value : "",
    })),
    ...(draft ? [{ id: "draft", regions: draft.regions, here: draft.version === version, words: draft.words ?? "" }] : []),
  ], [comments, draft, version]);
  // What is said of a text's own place is looked at in this version too: it may be shown another way than it was then.
  // A PDF's pages are the same everywhere, and of words cut as they were kept the part alone is whole.
  const placed = pdf !== null;
  const sought = useMemo(() => all.flatMap(({ id, regions, here, words }): Sought[] =>
    (!worded || !words || !regions.length || (here && !regions[0].text && (placed || (!flowed && words.length >= QUOTED_MOST))) ? [] : [{ id, words, ...(here ? { kept: regions[0] } : {}) }])),
  [all, worded, flowed, placed]);
  const found = useMovedWords(sought, doc, pdf, drawn);
  return useMemo(() => {
    const wanted = new Set(sought.map(({ id }) => id));
    return new Map(all.map(({ id, regions, here, words }): [string, Standing] => {
      if (!regions.length || (here && !wanted.has(id))) return [id, { regions }];
      const now = found.get(id);
      if (now?.length) return [id, { regions: now }];
      if (here && !flowed && !regions[0].text) return [id, { regions }];
      if (wanted.has(id) && !now) return [id, { regions: [], sought: true }];
      return [id, here ? { regions: [] } : { regions: [], earlier: words }];
    }));
  }, [all, sought, found, flowed]);
}

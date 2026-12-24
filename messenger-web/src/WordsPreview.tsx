// A file of words alone on a message: its name, its first five lines, each
// numbered, and how many there are in all to open its details. Read once it is
// near the screen, and anew as the file changes; a read that failed says why,
// with trying again, and is read again as the live line comes back — it is
// never kept as a file with no words to show.
import { useEffect, useRef, useState } from "react";
import { readsFromRight } from "@leafen/shared-web/readingSides";

import { callMethod } from "./api";
import { ReadFailed } from "./FailedLine";
import { useLive } from "./liveBus";
import type { Words } from "./words";

const SHOWN = 5;
// Its first lines, how many it has in all where the server counts them (a
// file one may edit, which is never long), and whether there are more.
type Read = { lines: string[]; of?: number; more: boolean };
const known = new Map<string, Read | null>();

// What reading it answered: its lines, null for a file with none to show, or why it couldn't be read.
async function read(file: string): Promise<Read | null | { why: string }> {
  const answer = await callMethod("files.info", { file, content: "true" });
  if (!answer.ok) return { why: answer.error || "network" };
  const read = answer.file;
  if (read?.content === undefined) return null;
  const lines = read.content.split("\n");
  // The first part alone is read: its lines are all of them only when nothing comes after.
  const of = read.lines ?? (read.content_next ? undefined : lines.length);
  return { lines: lines.slice(0, SHOWN), of, more: Boolean(read.content_next) || lines.length > SHOWN };
}

export function WordsPreview({ t, file, onOpen }: { t: Words; file: string; onOpen: () => void }) {
  const [shown, setShown] = useState<Read | null | undefined>(known.get(file));
  const [why, setWhy] = useState("");
  const place = useRef<HTMLDivElement>(null);
  const look = () => {
    setWhy("");
    void read(file).then((one) => {
      if (one && "why" in one) return setWhy(one.why);
      known.set(file, one);
      setShown(one);
    });
  };
  useEffect(() => {
    if (known.has(file) || !place.current) return;
    const near = new IntersectionObserver((seen) => seen.some((one) => one.isIntersecting) && (near.disconnect(), look()), { rootMargin: "400px" });
    near.observe(place.current);
    return () => near.disconnect();
  }, [file]);
  useLive((event) => {
    if ((event.type === "file_change" && event.file_id === file) || (event.type === "hello" && why)) look();
  });
  if (why) return <ReadFailed t={t} why={why} words={t("filePreviewFailed")} onRetry={look} />;
  if (shown === null) return null;
  return (
    <div className="m-words-preview" ref={place} aria-busy={shown === undefined}>
      <ol dir={readsFromRight() ? "auto" : undefined}>{(shown?.lines ?? Array<string>(SHOWN).fill("")).map((line, at) => <li key={at}>{line || "\u200b"}</li>)}</ol>
      {shown?.more && <button type="button" onClick={onOpen}>{shown.of ? t("wordsMore", { count: shown.of }) : t("wordsMoreUncounted")}</button>}
    </div>
  );
}

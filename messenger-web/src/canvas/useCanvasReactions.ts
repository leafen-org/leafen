// The emoji people put on a canvas's sections: read as the canvas opens, shown
// at once as the reader presses one, and kept as the live line tells of
// others'. A read that failed says why (why), to be read again, rather than
// reading as none put on.
import { useCallback, useEffect, useRef, useState } from "react";

import { act } from "../act";
import { callMethod, list } from "../api";
import type { CanvasReaction } from "../filesWire.generated";
import { useLive } from "../liveBus";

/** An emoji on a section, the words it was put on, and who put it there. */
export type Reacted = Omit<CanvasReaction, "count">;

/** The reactions with one person's put on a section, or taken off. */
export function reacted(all: Reacted[], one: { anchor: string; name: string; quote: string }, user: string, added: boolean): Reacted[] {
  const had = all.find((other) => other.anchor === one.anchor && other.name === one.name);
  if (!had) return added ? [...all, { ...one, users: [user] }] : all;
  if (had.users.includes(user) === added) return all;
  const users = added ? [...had.users, user] : had.users.filter((other) => other !== user);
  return users.length === 0 ? all.filter((other) => other !== had) : all.map((other) => (other === had ? { ...had, users } : other));
}

export function useCanvasReactions(file: string, me: string) {
  const [all, setAll] = useState<Reacted[]>([]);
  const [why, setWhy] = useState("");
  const turn = useRef(0);
  const load = useCallback(() => {
    const mine = ++turn.current;
    void callMethod("files.reactions.list", { file }).then((answer) => {
      if (mine !== turn.current) return;
      setWhy(answer.ok ? "" : answer.error || "network");
      if (answer.ok) setAll(list(answer, "reactions") ?? []);
    });
  }, [file]);
  useEffect(() => {
    setAll([]);
    load();
    return () => void turn.current++;
  }, [load]);
  useLive((event) => {
    if (event.type === "hello") load();
    if (event.type !== "file_reaction" || event.file_id !== file) return;
    setAll((now) => reacted(now, { anchor: String(event.anchor), name: String(event.name), quote: String(event.quote ?? "") }, String(event.user), event.added === true));
  });
  const react = (one: { anchor: string; name: string; quote: string }) => {
    const added = !all.some((other) => other.anchor === one.anchor && other.name === one.name && other.users.includes(me));
    setAll((now) => reacted(now, one, me, added));
    void act(`files.reactions.${added ? "add" : "remove"}`, { file, ...one }).then((went) => went || load());
  };
  return { all, react, why, again: load };
}

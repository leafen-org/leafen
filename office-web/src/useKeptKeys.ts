// The keys kept while an editor opens its file (keptKeys.ts), by what shows.
import { useLayoutEffect, useRef, type RefObject } from "react";
import { keepKeys, type HeldKeys, type Told } from "./keptKeys";

/** The keys the person presses while `holding`: theirs (`user`), over the file `fileId`. */
export function useKeptKeys(stage: RefObject<HTMLElement | null>, holding: boolean, told: (what: Told) => void, user: string, fileId: string): RefObject<HeldKeys | null> {
  const keys = useRef<HeldKeys | null>(null);
  useLayoutEffect(() => {
    const all = stage.current?.closest<HTMLElement>(".office-stage");
    if (!holding || !all) return;
    const held = (keys.current = keepKeys(all, told, { user, fileId }));
    return () => held.release();
  }, [stage, holding, told, user, fileId]);
  return keys;
}

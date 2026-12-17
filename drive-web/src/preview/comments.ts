// The comments on the file previewed, as the drive keeps them beside it:
// read anew after each change, and once more each half minute while the
// preview stays open, as others may comment meanwhile.
import { useCallback, useEffect, useState } from "react";
import { readAnchor, writeAnchor, type Region } from "./anchors";
import { previewApi, type DriveComment } from "./previewApi";

const AGAIN = 30_000;

/** Which comments are shown: none, those open, or the resolved too. */
export type CommentsShown = "hidden" | "open" | "all";

export type Draft = { regions: Region[]; words?: string };

export function useComments(fileId: string | undefined, fail: (error: unknown) => void) {
  const [comments, setComments] = useState<DriveComment[]>([]);
  const load = useCallback(async () => {
    if (!fileId) return setComments([]);
    setComments(await previewApi.comments(fileId));
  }, [fileId]);
  useEffect(() => {
    setComments([]);
    load().catch(() => undefined);
    const timer = window.setInterval(() => document.visibilityState === "visible" && load().catch(() => undefined), AGAIN);
    return () => window.clearInterval(timer);
  }, [load]);
  /** Does something to the comments, then reads them; whether it was done. */
  const change = useCallback(
    async (work: () => Promise<unknown>): Promise<boolean> => {
      try {
        await work();
        await load();
        return true;
      } catch (error) {
        fail(error);
        return false;
      }
    },
    [load, fail],
  );
  return { comments, change };
}

export function commentBody(draft: Draft, text: string, revision: string | undefined, pages: number) {
  return {
    content: text,
    ...(draft.regions.length ? { anchor: writeAnchor(draft.regions, revision, pages) } : {}),
    ...(draft.words ? { quotedFileContent: { mimeType: "text/plain", value: draft.words.slice(0, 2000) } } : {}),
  };
}

export const regionsOfComment = (comment: DriveComment): Region[] => readAnchor(comment.anchor);

/** The moment of a film a comment is about, where it has one. */
export const timeOf = (regions: Region[]): number | undefined => regions.find((region) => region.time !== undefined)?.time;

/** The addresses a comment names with @, as the server reads them. */
export function namedIn(text: string): string[] {
  const found = [...text.matchAll(/(?:^|[\s(,;])[@+]([^\s@<>(),;]+@[^\s@<>(),;]+\.[^\s@<>(),;.!?:]+)/g)].map((match) => match[1]);
  return [...new Set(found)];
}

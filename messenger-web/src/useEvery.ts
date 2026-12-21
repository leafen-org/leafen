// A list read to its end, every page of it, for what chooses from all of it
// (a workspace's channels, the reader's direct messages): known once the
// first has come, and one that couldn't be read says why.
import { useEffect } from "react";

import { callMethod, list, nextCursor } from "./api";
import { PAGE } from "./every";
import { useRead, type Read } from "./useRead";

export function useEvery<T>(method: string, field: string, args: Record<string, string> = {}): Read<T> {
  const read = useRead<T>(`${method} ${JSON.stringify(args)}`, async (cursor) => {
    const answer = await callMethod(method, { limit: PAGE, ...args, ...(cursor ? { cursor } : {}) });
    const items = list<T>(answer, field);
    return items ? { items, next: nextCursor(answer) } : { why: answer.ok ? "network" : answer.error };
  }, true);
  useEffect(() => {
    if (read.left && !read.reading && !read.why) read.next();
  });
  return read;
}

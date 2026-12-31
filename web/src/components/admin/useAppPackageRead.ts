import { useCallback, useEffect, useRef, useState } from "react";

/**
 * A package of either kind being read before its review: an app file the
 * person chose, an app a catalog holds, or one in a GitHub release. Its
 * window says which and what it is doing from the press on, and why it
 * stopped if it did (2026-11-12: a 78 MB file left the settings dimmed for
 * 10–15 seconds with no word).
 */
export type AppPackageReading = {
  source: "file" | "catalog" | "github" | "link";
  /** The file's name, the app's, or a GitHub release's address; none when only its address is known. */
  name?: string;
  /** The file's size, the catalog app's version, or the repository an installed app came from. */
  detail?: string;
  /** Why it couldn't be read; its window offers another try. */
  failure?: string;
};

type Read<Review> = {
  what: Omit<AppPackageReading, "failure">;
  load: (signal: AbortSignal) => Promise<Review>;
  failureText: (failure: unknown) => string;
};

/**
 * Reads one package at a time for its review: a new read, or closing the
 * window, stops the one before. The review is handed on once read.
 */
export function useAppPackageRead<Review>(onReview: (review: Review) => void) {
  const [reading, setReading] = useState<AppPackageReading | null>(null);
  const latest = useRef(onReview);
  latest.current = onReview;
  const current = useRef<{ read: Read<Review>; abort: AbortController } | null>(null);
  useEffect(() => () => current.current?.abort.abort(), []);

  const start = useCallback((read: Read<Review>) => {
    current.current?.abort.abort();
    const abort = new AbortController();
    current.current = { read, abort };
    setReading(read.what);
    read.load(abort.signal).then((review) => {
      if (abort.signal.aborted) return;
      current.current = null;
      setReading(null);
      latest.current(review);
    }, (failure: unknown) => {
      if (abort.signal.aborted) return;
      setReading({ ...read.what, failure: read.failureText(failure) });
    });
  }, []);

  const read = useCallback((what: Read<Review>["what"], load: Read<Review>["load"], failureText: Read<Review>["failureText"]) => {
    start({ what, load, failureText });
  }, [start]);

  /** The same read once more, after it failed. */
  const again = useCallback(() => {
    if (current.current) start(current.current.read);
  }, [start]);

  const stop = useCallback(() => {
    current.current?.abort.abort();
    current.current = null;
    setReading(null);
  }, []);

  return { reading, read, again, stop };
}

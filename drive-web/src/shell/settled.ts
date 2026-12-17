// Words typed to find something, once the typing rests: each letter asks nothing.
import { useEffect, useState } from "react";

/** A text that is looked for only once the typing rests. */
export function useSettled(text: string): string {
  const [settled, setSettled] = useState(text);
  useEffect(() => {
    const wait = window.setTimeout(() => setSettled(text), 200);
    return () => window.clearTimeout(wait);
  }, [text]);
  return settled;
}

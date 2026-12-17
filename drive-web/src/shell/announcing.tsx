// What changed on the page without taking the keyboard there, said to who
// listens to it (a polite live region).
import { useEffect, useState } from "react";

let listen: ((text: string) => void) | null = null;

/** Says a text once to a screen reader. */
export function announce(text: string): void {
  listen?.(text);
}

export function Announcer() {
  const [said, setSaid] = useState({ text: "", turn: 0 });
  useEffect(() => {
    listen = (text) => setSaid((was) => ({ text, turn: was.turn + 1 }));
    return () => {
      listen = null;
    };
  }, []);
  // The same words again are said again only where the text changes.
  return (
    <div className="visually-hidden" role="status" aria-live="polite">
      {said.text + (said.turn % 2 ? " " : "")}
    </div>
  );
}

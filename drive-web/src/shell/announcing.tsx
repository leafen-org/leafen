// What changed on the page without taking the keyboard there, said to who
// listens to it: what is being done at once (an assertive live region), what
// came of it after what is being read (a polite one).
import { useEffect, useState } from "react";

type Said = { text: string; turn: number };

let listen: ((text: string, urgent: boolean) => void) | null = null;

/** Says a text once to a screen reader; `urgent` for what is being done, which is said over what is read. */
export function announce(text: string, urgent = false): void {
  listen?.(text, urgent);
}

export function Announcer() {
  const [polite, setPolite] = useState<Said>({ text: "", turn: 0 });
  const [urgent, setUrgent] = useState<Said>({ text: "", turn: 0 });
  useEffect(() => {
    listen = (text, now) => (now ? setUrgent : setPolite)((was) => ({ text, turn: was.turn + 1 }));
    return () => {
      listen = null;
    };
  }, []);
  // The same words again are said again only where the text changes.
  const words = (said: Said) => said.text + (said.turn % 2 ? " " : "");
  return (
    <>
      <div className="visually-hidden" role="status" aria-live="polite">
        {words(polite)}
      </div>
      <div className="visually-hidden" aria-live="assertive">
        {words(urgent)}
      </div>
    </>
  );
}

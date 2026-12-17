// What a workflow window says of the fields it can't do without, as Slack's
// do: its button stays dim until something in it is touched — one already
// kept, until it is —; a field left empty is marked as it is left, and every
// empty one as the button is pressed: a red edge and "이 필드는 필수입니다."
// under it, the button dim again while any is. A field filled is no longer
// marked. Some are marked without words (an emoji, a form's questions: Slack
// says nothing of them); a field may say its own (a form's title).
import { createContext, useContext, useEffect, useRef, useState, type FocusEvent, type ReactNode } from "react";

import * as I from "../icons";
import type { Word, Words } from "../words";

type Marks = {
  // Whether a field is marked.
  said: (name: string) => boolean;
  // A field left: marked when it is empty.
  left: (name: string) => void;
};

const Marked = createContext<Marks>({ said: () => false, left: () => {} });

/** A window's fields that can't be left empty: of, what it now asks of (marks
 * start anew when that changes); empty, the names of those that are now;
 * kept, whether what it changes was kept before; changed, whether it was. */
export function useRequired(of: string, empty: string[], kept: boolean, opts: { open?: boolean; changed?: boolean } = {}) {
  const [touched, setTouched] = useState(false);
  const [marked, setMarked] = useState<string[]>([]);
  const [asked, setAsked] = useState(of);
  if (asked !== of) {
    setAsked(of);
    setTouched(false);
    setMarked([]);
  }
  const shown = marked.filter((name) => empty.includes(name));
  // Slack's: dim while nothing in it was touched (but for a new one with nothing missing,
  // or one whose button is open from the start), and while a field is marked.
  const untouched = !touched && !opts.changed && !opts.open && (kept || empty.length > 0);
  const dim = shown.length > 0 || untouched;
  const marks: Marks = {
    said: (name) => shown.includes(name),
    left: (name) => {
      setTouched(true);
      if (empty.includes(name)) setMarked((now) => (now.includes(name) ? now : [...now, name]));
    },
  };
  return {
    dim,
    // Something in it was touched: a field entered or changed.
    touch: () => setTouched(true),
    /** The button pressed: true to go on; else every field missing is marked (the
     * one just left too, its mark come as the press took the focus from it). */
    press: (): boolean => {
      if (untouched) return false;
      if (empty.length === 0) return true;
      setMarked(empty);
      return false;
    },
    marks,
  };
}

/** The fields of a window that marks them (what holds them hears their focus, to touch it). */
export const RequiredHere = (props: { marks: Marks; children: ReactNode }) => <Marked.Provider value={props.marks}>{props.children}</Marked.Provider>;

/** A field's own mark: whether it is marked, and what tells when it is left;
 * empty, whether it is now (one emptied with the focus gone from it — its
 * picked chip taken off — is left, too). */
export function useMark(name: string, empty = false) {
  const marks = useContext(Marked);
  const box = useRef<HTMLElement | null>(null);
  const was = useRef(empty);
  useEffect(() => {
    if (empty && !was.current && !box.current?.contains(document.activeElement)) marks.left(name);
    was.current = empty;
  }, [empty]);
  return {
    said: marks.said(name),
    ref: (element: HTMLElement | null) => void (box.current = element),
    // Left when the focus goes out of the field, not into another of its parts.
    onBlur: (event: FocusEvent<HTMLElement>) => {
      if (!event.currentTarget.contains(event.relatedTarget as Node | null)) marks.left(name);
    },
  };
}

/** What is said under a marked field. */
export function Said(props: { t: Words; word?: Word }) {
  return <small className="m-wf-said" role="alert"><I.Warning size={14} /> {props.t(props.word ?? "dialogRequired")}</small>;
}

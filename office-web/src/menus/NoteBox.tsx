// A sheet's Insert › Note and ⇧F2, as the original's: a box by the cell
// chosen, its words written in place ("Type here" before any), kept as the
// cell's note when the box is left — by a click away or Esc — and taken away
// when its words are all cleared. The note is the spreadsheet's own: where it
// won't have one, on a protected sheet say, the box stays with what was
// written and says so, and goes when it is left again.
import { useEffect, useRef, useState } from "react";
import { t, type MessageKey } from "../i18n";
import { whyNot } from "../protectedSheet";

type Control = { execute: (command: string, params?: object) => Promise<unknown> };
type Cell = { cell: string; comment: { text?: string; threaded?: boolean } | null };

export function NoteBox({ control, at, onClose, onNotHere }: {
  control: Control;
  at: { x: number; y: number };
  onClose: () => void;
  /** Says a note can't be put where it was asked for. */
  onNotHere: () => void;
}) {
  const [cell, setCell] = useState<string | null>(null);
  const [text, setText] = useState("");
  const had = useRef("");
  /** The words the spreadsheet wouldn't have, as the box was left, and why. */
  const [refused, setRefused] = useState<{ words: string; why: MessageKey } | null>(null);
  const field = useRef<HTMLTextAreaElement>(null);

  // Read once, as the box opens: what is being written isn't read over.
  useEffect(() => {
    void (control.execute("cell.get") as Promise<Cell>).then((found) => {
      // A cell of a workbook has a note or a comment with its replies: a note would take the comment's place.
      if (found.comment?.threaded) return onNotHere(), onClose();
      setCell(found.cell);
      const note = found.comment?.text ?? "";
      had.current = note;
      setText(note);
      window.setTimeout(() => field.current?.select());
    }, () => onClose());
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [control]);

  const leave = () => {
    const words = text.trim();
    if (!cell || words === had.current.trim() || text === refused?.words) return onClose();
    void (words ? control.execute("review.newNote", { cell, text }) : control.execute("review.deleteComment", { cell })).then(onClose, (error) => {
      setRefused({ words: text, why: whyNot(error) });
      window.setTimeout(() => field.current?.focus());
    });
  };
  // Kept on the screen: to the cell's right, as the original's, or to its left near the edge.
  const left = Math.min(at.x, window.innerWidth - 234);
  const top = Math.min(at.y, window.innerHeight - 110);
  return (
    <>
      <div className="note-over" onPointerDown={leave} />
      <div className="note-box" style={{ left, top }}>
        <textarea ref={field} value={text} placeholder={t("note.typeHere")} aria-label={t("insert.note")} onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), leave())} />
        {refused && <p className="box-refused" role="alert">{t(refused.why)}</p>}
      </div>
    </>
  );
}

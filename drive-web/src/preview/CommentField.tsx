// The field a comment or a reply is written in: @ names someone, whom the
// comment can then be given to as a task; ⌘Enter sends it. A reply's field
// stays for the next: its words leave it as they go, so what is typed
// straight after is the next reply's, and words that didn't go come back to
// it. One that closes once its words are kept (a new comment, an edit) holds
// them as they were till then.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { giveWordsBack } from "@leafen/shared-web/wordsBack";
import { api, type Person } from "../api";
import { initials } from "../format";
import { t } from "../i18n";
import { namedIn } from "./comments";

export function CommentField({ initial = "", placeholder, action, focus = false, tasks = true, stays = false, onSend, onCancel }: {
  initial?: string; placeholder: string; action: string; focus?: boolean; tasks?: boolean; /** It stays for the next words once these are sent. */ stays?: boolean;
  onSend: (text: string, assignee: string | null) => Promise<boolean>; onCancel: () => void;
}) {
  const [text, setText] = useState(initial);
  const [open, setOpen] = useState(focus || initial !== "");
  const [people, setPeople] = useState<Person[]>([]);
  const [at, setAt] = useState(0);
  const [given, setGiven] = useState(false);
  const [busy, setBusy] = useState(false);
  const field = useRef<HTMLTextAreaElement>(null);
  useLayoutEffect(() => {
    const area = field.current;
    if (!area) return;
    area.style.height = "auto";
    area.style.height = `${area.scrollHeight + 2}px`;
  }, [text]);
  useEffect(() => {
    if (!focus) return;
    const area = field.current;
    area?.focus({ preventScroll: true });
    area?.setSelectionRange(area.value.length, area.value.length);
  }, [focus]);
  // The name being written after an @ at the caret.
  const naming = () => {
    const area = field.current;
    const before = area ? area.value.slice(0, area.selectionStart) : "";
    return /(?:^|[\s(,;])@([^\s@]*)$/.exec(before)?.[1];
  };
  useEffect(() => {
    const name = naming();
    if (name === undefined) return setPeople([]);
    let live = true;
    const timer = window.setTimeout(() => {
      api.people(name).then((answer) => live && (setPeople(answer.people.filter((person) => person.emailAddress)), setAt(0)), () => live && setPeople([]));
    }, 120);
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [text]);
  const named = namedIn(text);
  const pick = (person: Person) => {
    const area = field.current;
    if (!area) return;
    const caret = area.selectionStart;
    const start = area.value.slice(0, caret).lastIndexOf("@");
    const next = `${area.value.slice(0, start)}@${person.emailAddress} ${area.value.slice(caret)}`;
    setText(next);
    setPeople([]);
    window.requestAnimationFrame(() => {
      area.focus();
      const to = start + person.emailAddress.length + 2;
      area.setSelectionRange(to, to);
    });
  };
  const send = async () => {
    const words = text.trim();
    if (!words || (busy && !stays)) return;
    const assignee = given && named.length ? named[0] : null;
    if (stays) {
      const going = onSend(words, assignee);
      setText("");
      setGiven(false);
      if (!(await going)) {
        giveWordsBack(words, setText);
        if (assignee) setGiven(true);
      } else if (!field.current?.value.trim()) setOpen(false);
      return;
    }
    setBusy(true);
    const done = await onSend(words, assignee);
    setBusy(false);
    if (done) {
      setText("");
      setOpen(false);
      setGiven(false);
    }
  };
  return (
    <div className="pv-field">
      <div className="pv-field-box">
        <textarea
          ref={field}
          rows={1}
          value={text}
          readOnly={busy && !stays}
          placeholder={placeholder}
          aria-label={placeholder}
          aria-expanded={people.length > 0}
          aria-autocomplete="list"
          onFocus={() => setOpen(true)}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            event.stopPropagation();
            if (people.length) {
              if (event.key === "ArrowDown" || event.key === "ArrowUp") {
                event.preventDefault();
                return setAt((at + (event.key === "ArrowDown" ? 1 : people.length - 1)) % people.length);
              }
              if ((event.key === "Enter" && !event.nativeEvent.isComposing) || event.key === "Tab") {
                event.preventDefault();
                return pick(people[at]);
              }
              if (event.key === "Escape") return setPeople([]);
            }
            if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
              event.preventDefault();
              void send();
            } else if (event.key === "Escape") {
              setText("");
              setOpen(false);
              onCancel();
            }
          }}
        />
        {people.length > 0 && (
          <div className="pv-people" role="listbox">
            {people.map((person, index) => (
              <div key={person.permissionId} role="option" aria-selected={index === at} onMouseEnter={() => setAt(index)} onMouseDown={(event) => (event.preventDefault(), pick(person))}>
                <span className="avatar">{initials(person.displayName || person.emailAddress)}</span>
                <span>
                  <b>{person.displayName || person.emailAddress}</b>
                  <small>{person.emailAddress}</small>
                </span>
              </div>
            ))}
          </div>
        )}
      </div>
      {tasks && named.length > 0 && (
        <label className="pv-give">
          <input type="checkbox" checked={given} onChange={(event) => setGiven(event.target.checked)} />
          {t("comment.assignTo", { who: named[0] })}
        </label>
      )}
      <p className="pv-field-note">{t("comment.seenByViewers")}</p>
      {named.length > 0 && <p className="pv-field-note">{t("comment.mentionNote")}</p>}
      {open && (
        <div className="pv-field-actions">
          <button
            className="text-button"
            onClick={() => {
              setText("");
              setOpen(false);
              onCancel();
            }}
          >
            {t("dialog.cancel")}
          </button>
          <button className="pill-button primary" disabled={!text.trim() || (busy && !stays)} onClick={() => void send()}>
            {action}
          </button>
        </div>
      )}
    </div>
  );
}

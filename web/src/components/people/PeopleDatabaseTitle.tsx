import { useEffect, useLayoutEffect, useRef, useState, type ClipboardEvent, type KeyboardEvent } from "react";
import { PeopleDatabaseIcon } from "@/components/page/PageIcon";
import { composedWordsGo } from "@/lib/composedWordsGo";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { PEOPLE_SERVER_NAME } from "@/lib/peopleDatabaseName";
import { ownWords } from "@/lib/textDirection";
import styles from "./PeopleView.module.css";

const TYPING_PAUSE_MS = 300;

/**
 * People's title over its database: its icon and its name
 * (peopleDatabaseName.ts), which its workspace's owner types on — plain words on one line, shown as typed and written once the
 * typing pauses or leaves it, as a cell's typed value (lib/typedWrites.ts),
 * through the adapter's changeTitle; "People" faint while it is emptied, and
 * the server's name again once it is left so — and anyone else reads.
 */
export function PeopleDatabaseTitle({ name, placeholder, onRename }: {
  /** Its name as shown (peopleDatabaseName.ts). */
  name: string;
  /** What shows while its owner has emptied it: People in the reader's language. */
  placeholder: string;
  /** Its owner's, who renames it; none for a reader. */
  onRename?: (title: string) => void;
}) {
  const ref = useRef<HTMLSpanElement>(null);
  const composing = useRef(false);
  const pending = useRef<number | undefined>(undefined);
  const typed = useRef("");
  const rename = useRef(onRename);
  rename.current = onRename;
  const shown = useRef(name);
  shown.current = name;
  // Left empty, it takes the server's name again, which every place then shows.
  const flush = () => {
    making.ended();
    if (pending.current === undefined) return;
    window.clearTimeout(pending.current);
    pending.current = undefined;
    rename.current?.(typed.current.trim() ? typed.current : PEOPLE_SERVER_NAME);
  };
  const flushRef = useRef(flush);
  flushRef.current = flush;
  // What is typed and not written yet goes with the page as it goes, or with the title, letters still being made too.
  const [making] = useState(() => composedWordsGo(() => { flushRef.current(); }));
  useEffect(() => () => flushRef.current(), []);
  // Its words as kept, put in while the owner isn't typing in it — never as
  // the element's children, which would move the caret as its name follows the typing.
  useLayoutEffect(() => {
    const element = ref.current;
    if (!element || document.activeElement === element) return;
    if (element.textContent !== name) element.textContent = name;
  }, [name]);
  if (!onRename) {
    return <h1 className={styles.directoryTitle}><PeopleDatabaseIcon pixels={36} /><span {...ownWords()}>{name}</span></h1>;
  }
  const write = () => {
    typed.current = (ref.current?.textContent ?? "").replace(/\s+/g, " ");
    // Emptied, its placeholder shows (a <br> the browser leaves keeps :empty from holding).
    ref.current?.toggleAttribute("data-empty", !typed.current.trim());
    window.clearTimeout(pending.current);
    making.made();
    if (composing.current) { pending.current = 0; return; }
    pending.current = window.setTimeout(flush, TYPING_PAUSE_MS);
  };
  // Left, it shows its name as kept, which a write made while typing may have changed already.
  const leave = () => {
    flush();
    const element = ref.current;
    if (element && element.textContent !== shown.current) element.textContent = shown.current;
    element?.removeAttribute("data-empty");
  };
  const keys = (event: KeyboardEvent<HTMLSpanElement>) => {
    if (fieldEnter(event)) {
      event.preventDefault();
      ref.current?.blur();
    }
  };
  const paste = (event: ClipboardEvent<HTMLSpanElement>) => {
    event.preventDefault();
    document.execCommand("insertText", false, event.clipboardData.getData("text/plain").replace(/\s+/g, " "));
  };
  return (
    <h1 className={styles.directoryTitle}>
      <PeopleDatabaseIcon pixels={36} />
      <span ref={ref} className={styles.directoryTitleText} contentEditable="plaintext-only" suppressContentEditableWarning spellCheck={false}
        role="textbox" aria-label={placeholder} data-placeholder={placeholder} data-people-title {...ownWords()}
        onInput={write} onBlur={leave} onKeyDown={keys} onPaste={paste}
        onCompositionStart={() => { composing.current = true; }} onCompositionEnd={() => { composing.current = false; write(); }} />
    </h1>
  );
}

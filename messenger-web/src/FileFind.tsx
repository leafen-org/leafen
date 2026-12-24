// The search box over a list of files — to pick from, the Files tab's, a
// conversation's —, with what it suggests under it as one types: finding all
// that match, which Enter does, and the files whose names hold what is typed,
// each picked as it is pressed.
import { readsFromRight, wayOf } from "@leafen/shared-web/readingSides";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useRef, useState, type KeyboardEvent } from "react";

import { FileFace } from "./FileFace";
import { GIVEN_KINDS } from "./fileKinds";
import * as I from "./icons";
import { marked } from "./nameMatch";
import { readFiles, useSoon, type Filed } from "./readFiles";
import { Catch } from "./Under";
import type { Words } from "./words";

// How many files it names.
const MOST = 5;

export function FileFind(props: {
  t: Words;
  // What the box asks for, and which files it finds among (files.list's arguments): any by themselves.
  label?: string;
  among?: Record<string, string>;
  still?: boolean;
  onFind: (words: string) => void;
  onPick: (file: Filed) => void;
}) {
  const { t, label = t("searchFiles") } = props;
  const [typed, setTyped] = useState("");
  const [open, setOpen] = useState(false);
  const [chosen, setChosen] = useState(0);
  const [found, setFound] = useState<Filed[]>([]);
  const box = useRef<HTMLInputElement>(null);
  const words = typed.trim(), wanted = words.toLowerCase();
  const nameOf = (file: Filed) => file.title || t(GIVEN_KINDS[file.mimetype] === "list" ? "untitledList" : "untitled");
  const soon = useSoon(words, 150);
  useEffect(() => {
    if (!soon) return;
    let here = true;
    // quiet: unread, it only suggests none; finding them all says why.
    void readFiles({ query: soon, sort: "viewed", ...props.among }, "").then((read) => here && "items" in read && setFound(read.items));
    return () => void (here = false);
  }, [soon]);
  // Those read for what was typed a moment ago hold it still, or aren't named.
  const named = wanted ? found.filter((one) => nameOf(one).toLowerCase().includes(wanted)).slice(0, MOST) : [];
  const shows = open && words !== "";
  const at = Math.min(chosen, named.length);
  const type = (next: string) => {
    setTyped(next);
    setChosen(0);
    setOpen(true);
    if (!next.trim()) props.onFind("");
  };
  const take = (row: number) => {
    setOpen(false);
    if (row > 0) props.onPick(named[row - 1]);
    else props.onFind(words);
  };
  const onKey = (event: KeyboardEvent) => {
    if (event.nativeEvent.isComposing) return;
    if (event.key === "Enter" && words) (event.preventDefault(), take(shows ? at : 0));
    if (!shows) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      setChosen((at + (event.key === "ArrowDown" ? 1 : named.length)) % (named.length + 1));
    }
  };
  // Drawn under a pointer at rest, a row isn't chosen by it: a move chooses.
  const row = (index: number, children: React.ReactNode) => (
    <div key={index} id={`m-file-suggest-${index}`} role="option" aria-selected={index === at} className="m-quick-row" onMouseMove={() => setChosen(index)}
      onMouseDown={(event) => event.preventDefault()} onClick={() => take(index)}>
      {children}
      {index === at && <kbd className="m-quick-enter">Enter</kbd>}
    </div>
  );
  return (
    <div className="m-file-find">
      {shows && <Catch keepFocus onClose={() => setOpen(false)} />}
      <div className="m-dms-find m-files-find">
        <I.Search size={18} />
        <span className="m-quick-input" dir={typed && readsFromRight() ? wayOf(typed) : undefined}>
          <input ref={box} autoFocus={!props.still} value={typed} role="combobox" aria-expanded={shows} aria-controls="m-file-suggests" aria-activedescendant={shows ? `m-file-suggest-${at}` : undefined}
            aria-label={label} placeholder={label} onChange={(event) => type(event.target.value)} onKeyDown={onKey} />
          {typed && at === 0 && <span className="m-quick-rest" aria-hidden="true"><span className="m-quick-typed">{typed}</span>{` — ${t("search")}`}</span>}
        </span>
        {typed && <button type="button" className="m-quick-clear" onClick={() => (type(""), box.current?.focus())}>{t("clearWord")}</button>}
      </div>
      {shows && (
        <div className="m-file-suggest">
          <div id="m-file-suggests" role="listbox" aria-label={t("searchSuggestions")}>
            {row(0, <><span className="m-quick-icon"><I.Search size={16} /></span><span className="m-quick-name">{sentencePlaces({ query: <strong>{words}</strong> }, (place) => t("showResultsFor", place))}</span></>)}
            {named.length > 0 && <div className="m-quick-line" role="separator" />}
            {named.map((file, index) => row(index + 1, <><FileFace file={file} size={14} /><span className="m-quick-name">{marked(nameOf(file), wanted)}</span></>))}
          </div>
          <div className="m-quick-foot"><kbd>↑</kbd><kbd>↓</kbd>{t("selectWord")}</div>
        </div>
      )}
    </div>
  );
}

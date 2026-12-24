// The search box: the words of a search in it and its other conditions as chips
// under it, where it opens to what was searched for lately and, as the person
// types, to the files whose names hold the words, then those that hold them
// inside (suggesting.ts). The rest of a search begun
// before shows after the words, taken by Tab; arrows walk the lines, and Enter
// searches or opens the one it is on. A word that names a kind of file or a
// person turns the chips into those it may become, the first taken by Tab.
import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { api, type DriveFile, type Person } from "../api";
import { AdvancedSearch } from "../dialogs/AdvancedSearch";
import { useActions } from "../files/actions";
import { idOf } from "../files/PeopleChip";
import { kindIcon, ListChips } from "../files/SearchChips";
import { asksLabels, boxed, chipMade, heldByID, kindName, namedByChip, saidSearch, searchAddress, searchKinds, searchTerms, wordsApart, writeSearch, type Search } from "../files/searchQuery";
import { formatWhen, initials, shownKind, type Kind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { findPeople, useNames } from "../people";
import { go } from "../router";
import { useDrive } from "../state";
import { goBack, placeNow, type Place } from "./keyboardPlace";
import { suggested } from "./suggesting";

/** How long after a key the files are asked for, and how many lines of each kind show. */
const TYPED_WAIT_MS = 150;
const SEARCHES_SHOWN = 5;
const FILES_SHOWN = 5;

/** What a word typed may become: a kind of file, or a person whose files they made. */
type Hint = { kind: string } | { who: "me" | { id: string }; name: string };

/** A search in one folder, or for a label: it names them by their IDs, which tell no one anything later. Neither is kept among those lately made. */
const byItsID = (text: string) => /(^|\s)parent:(?!sharedWithMe\b)/.test(text) || asksLabels(text);

export function SearchBox({ initial }: { initial: string }) {
  const { about, openDialog } = useDrive();
  const root = about.rootFolderId;
  const actions = useActions();
  const [search, setSearch] = useState<Search>(() => begun(initial, root));
  const [open, setOpen] = useState(false);
  const [recent, setRecent] = useState<string[]>([]);
  const [files, setFiles] = useState<DriveFile[]>([]);
  const [found, setFound] = useState<Person[]>([]);
  const [at, setAt] = useState(-1);
  const form = useRef<HTMLFormElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const fold = useRef<HTMLButtonElement>(null);
  const from = useRef<Place | null>(null);
  useEffect(() => setSearch(begun(initial, root)), [initial, root]);
  // A search kept among those lately made however it was asked — the box, its window or an address.
  useEffect(() => {
    if (initial.trim() && !byItsID(initial)) void api.keepSearch(initial.trim()).catch(() => undefined);
  }, [initial]);
  useEffect(() => {
    if (!open) return;
    const away = (event: Event) => {
      const target = event.target as HTMLElement | null;
      // A chip's menu opens over the page, not in the box.
      if (target && !form.current?.contains(target) && !target.closest(".menu-layer, .scrim")) setOpen(false);
    };
    window.addEventListener("mousedown", away, true);
    window.addEventListener("focusin", away);
    return () => {
      window.removeEventListener("mousedown", away, true);
      window.removeEventListener("focusin", away);
    };
  }, [open]);
  const typed = search.words;
  const asked = useMemo(() => written(search, root), [search, root]);
  // The files that hold the words typed, of what the chips ask.
  useEffect(() => {
    setAt(-1);
    const { words, conditions } = wordsApart(typed);
    // Chips alone ask too: the files they find, listed under the chips.
    if (!open || (!words.length && !asked)) return (setFiles([]), setFound([]));
    let live = true;
    const later = window.setTimeout(() => {
      // What the person took out of their views it suggests no more.
      const base = ["trashed = false", "removedByMe = false"];
      const rest = searchTerms(writeSearch({ ...search, title: undefined, words: conditions }, root), base);
      void suggested([...base, ...rest], words, FILES_SHOWN, (files) => live && setFiles(files));
      const last = words[words.length - 1];
      if (last) findPeople(last).then((answer) => live && setFound(answer.people), () => live && setFound([]));
      else setFound([]);
    }, TYPED_WAIT_MS);
    return () => {
      live = false;
      window.clearTimeout(later);
    };
  }, [asked, open]); // eslint-disable-line react-hooks/exhaustive-deps

  const wanted = typed.trim().toLowerCase();
  // Each as its line says it, those it holds by an ID by name, and found by that.
  const called = useNames(recent.flatMap(heldByID));
  const searches = recent
    .filter((text) => !byItsID(text))
    .map((text) => ({ text, said: saidSearch(text, called) }))
    // One the box asks already, its conditions as chips, isn't offered over again.
    .filter(({ text, said }) => !wanted || (said.toLowerCase().startsWith(wanted) && writeSearch(boxed(text, root), root).toLowerCase() !== asked.toLowerCase()))
    .slice(0, SEARCHES_SHOWN);
  // What the last word typed may become, while it is the end of what is typed.
  const word = typed === typed.trimEnd() ? (typed.trim().split(/\s+/).pop() ?? "").toLowerCase() : "";
  const hints = useMemo((): Hint[] => {
    if (word.length < 2 || /^-|:/.test(word)) return [];
    const begins = (said: string) => said.toLowerCase().split(/[\s()]+/).some((part) => part.startsWith(word));
    const me = about.user;
    const people: Hint[] = [
      ...(begins(me.displayName) ? [{ who: "me" as const, name: me.displayName }] : []),
      ...found.filter((person) => person.permissionId !== me.permissionId && begins(person.displayName || "")).map((person) => ({ who: { id: idOf(person) }, name: person.displayName })),
    ];
    return [...searchKinds.filter((kind) => kind !== search.type && begins(kindName(kind))).map((kind) => ({ kind })), ...people].slice(0, 3);
  }, [word, found, search.type, about.user]); // eslint-disable-line react-hooks/exhaustive-deps
  const hinted = (hint: Hint) => ("kind" in hint ? kindName(hint.kind) : hint.who === "me" ? t("people.meNamed", { name: hint.name }) : hint.name);
  const take = (hint: Hint) => {
    const words = typed.trimEnd().split(/\s+/).slice(0, -1).join(" ");
    if ("kind" in hint) setSearch({ ...search, words, type: hint.kind });
    else {
      setSearch({ ...search, words, people: [...(search.people ?? []), { who: hint.who, as: "creator" }] });
    }
    input.current?.focus();
  };
  // Taken by Tab: the first a word may become, else the rest of a search made before.
  const first = hints[0];
  const firstSaid = first ? hinted(first) : "";
  const ghost = first
    ? (firstSaid.toLowerCase().startsWith(word) ? firstSaid.slice(word.length) : "")
    : wanted && typed === typed.trimStart() && searches.length ? searches[0].said.slice(typed.length) : "";
  const lines: (() => void)[] = [...searches.map(({ text }) => () => run(text)), ...files.map((file) => () => (setOpen(false), actions.open(file)))];

  const show = () => {
    if (open) return;
    setOpen(true);
    api.searches().then((answer) => setRecent(answer.searches), () => undefined);
  };
  const run = (text: string) => {
    if (!text.trim()) return;
    // Searched again for other words, names alone are asked for still, and the box goes on saying the words.
    if (search.title && text === asked) chipMade(text.trim());
    setOpen(false);
    input.current?.blur();
    go(searchAddress(text.trim()));
  };
  const onKey = (event: KeyboardEvent) => {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      show();
      if (lines.length) setAt((now) => (event.key === "ArrowDown" ? (now + 1) % lines.length : (now <= 0 ? lines.length : now) - 1));
    } else if (event.key === "Tab" && !event.shiftKey && first) {
      event.preventDefault();
      take(first);
    } else if (event.key === "Tab" && !event.shiftKey && ghost) {
      event.preventDefault();
      const { text, said } = searches[0];
      setSearch(begun(written({ ...search, words: said === text ? typed + ghost : text }, root), root));
    } else if (event.key === "Escape" && open) {
      event.stopPropagation();
      setOpen(false);
      // Folded again where the window is narrow, the magnifier keeps the keys.
      if (!asked) window.setTimeout(() => fold.current?.checkVisibility() && fold.current.focus());
    } else if (event.key === "Escape") {
      // Its lines closed already, it is left: back to where the keyboard came from, or to the page.
      event.stopPropagation();
      input.current?.blur();
      if (from.current) goBack(from.current);
    }
  };
  return (
    <form
      ref={form}
      className={`search${open ? " search-open" : ""}${asked ? " searched" : ""}`}
      role="search"
      onSubmit={(event) => {
        event.preventDefault();
        if (at >= 0 && lines[at]) lines[at]();
        else run(asked);
      }}
    >
      {/* Where the window is narrow, the box folds to its magnifier till it is pressed. */}
      <button ref={fold} type="button" className="icon-button search-fold" aria-label={t("search.placeholder")} title={t("search.placeholder")}
        onClick={() => (show(), window.setTimeout(() => input.current?.focus()))}>
        <Icon name="search" />
      </button>
      <div className="search-line">
        <Icon name="search" />
        <span className="search-typed">
          <input
            ref={input}
            id="drive-search"
            role="combobox"
            autoComplete="off"
            aria-expanded={open}
            aria-controls="drive-search-lines"
            aria-activedescendant={open && at >= 0 ? `drive-search-${at}` : undefined}
            aria-label={t("search.placeholder")}
            placeholder={t("search.placeholder")}
            value={typed}
            onFocus={(event) => {
              if (event.relatedTarget && !form.current?.contains(event.relatedTarget)) from.current = placeNow(event.relatedTarget);
              show();
            }}
            onClick={show}
            onKeyDown={onKey}
            onChange={(event) => (show(), setSearch({ ...search, words: event.target.value }))}
          />
          {open && (ghost || first) && (
            <span className="search-ghost" aria-hidden>
              <span className="search-before">{typed}</span>
              {ghost}
              <kbd>Tab</kbd>
            </span>
          )}
        </span>
        {asked && (
          <button type="button" className="icon-button small search-clear" aria-label={t("search.clear")} onClick={() => (setSearch({ words: "" }), input.current?.focus())}>
            <Icon name="close" />
          </button>
        )}
        <button type="button" className="icon-button small" aria-label={t("search.advanced")} onClick={() => (setOpen(false), openDialog(<AdvancedSearch initial={asked} />))}>
          <Icon name="tune" />
        </button>
      </div>
      {open && (
        <div className="search-panel">
          <div className="search-chips">
            {hints.length ? (
              hints.map((hint) => (
                <button key={"kind" in hint ? hint.kind : typeof hint.who === "object" ? hint.who.id : hint.who} type="button" className="chip search-hint" onClick={() => take(hint)}>
                  {"kind" in hint ? <KindIcon kind={kindIcon[hint.kind] ?? (hint.kind as Kind)} size={18} /> : <span className="avatar">{initials(hint.name)}</span>}
                  {hinted(hint)}
                </button>
              ))
            ) : (
              <ListChips search={search} onChange={(patch) => setSearch({ ...search, ...patch })} />
            )}
          </div>
          <div id="drive-search-lines" role="listbox" aria-label={t("search.lines")} className="search-lines">
            {searches.map(({ text, said }, index) => (
              <div key={`searched ${text}`} id={`drive-search-${index}`} role="option" aria-selected={at === index} className={`search-row${at === index ? " on" : ""}`} onClick={() => run(text)}>
                <Icon name="search" size={18} />
                <span className="grow file-name">{marked(said, wanted ? [wanted] : [])}</span>
              </div>
            ))}
            {files.map((file, place) => {
              const index = searches.length + place;
              return (
                <div key={file.id} id={`drive-search-${index}`} role="option" aria-selected={at === index} className={`search-row search-file${at === index ? " on" : ""}`} onClick={lines[index]}>
                  <KindIcon kind={shownKind(file)} color={file.folderColorRgb} shared={file.shared} size={16} />
                  <span className="grow search-said">
                    <span className="file-name">{marked(file.name, wanted.split(/\s+/))}</span>
                    {/* Its owner by name, the person's own too. */}
                    <span className="muted">{file.owners?.[0]?.displayName ?? ""}</span>
                  </span>
                  <span className="search-when">{formatWhen(file.modifiedTime)}</span>
                </div>
              );
            })}
          </div>
          <div className="search-foot">
            <button type="button" className="text-button" onClick={() => (setOpen(false), openDialog(<AdvancedSearch initial={asked} />))}>
              {t("search.advanced")}
            </button>
            <button type="submit" className="text-button" disabled={!asked} onClick={() => setAt(-1)}>
              ↵ {t("search.all")}
            </button>
          </div>
        </div>
      )}
    </form>
  );
}

/** A search as the box holds it as its page opens: one a chip has just made of names alone says its words (title set), the rest as they are written. */
function begun(text: string, root: string): Search {
  const named = namedByChip(text, root);
  return named ? { ...boxed(text, root), words: named, title: named } : boxed(text, root);
}

/** The search the box holds, written: of names alone where its page asks them so. */
const written = (search: Search, root: string) =>
  writeSearch(search.title ? { ...search, title: search.words.trim() || undefined, words: "" } : search, root);

/** A name with what was typed marked: each word where it starts one. */
function marked(name: string, words: string[]): ReactNode {
  const looked = words.filter(Boolean).map((word) => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  if (!looked.length) return name;
  const parts = name.split(new RegExp(`((?<![\\p{L}\\p{N}])(?:${looked.join("|")}))`, "giu"));
  return parts.map((part, index) => (index % 2 ? <b key={index}>{part}</b> : part));
}

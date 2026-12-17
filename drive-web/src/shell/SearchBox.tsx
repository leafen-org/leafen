// The search box, as the original's: the words of a search in it and its
// other conditions as chips under it, where it opens to what was searched
// for lately and, as the person types, to the files whose names hold the
// words. The rest of a search begun before shows after the words, taken by
// Tab; arrows walk the lines, and Enter searches or opens the one it is on.
// A word that names a kind of file or a person turns the chips into those
// it may become, the first taken by Tab, as the original suggests them.
import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { api, quoted, type DriveFile, type Person } from "../api";
import { AdvancedSearch } from "../dialogs/AdvancedSearch";
import { useActions } from "../files/actions";
import { idOf, names } from "../files/PeopleChip";
import { kindIcon, ListChips } from "../files/SearchChips";
import { kindName, parseSearch, searchAddress, searchKinds, searchTerms, writeSearch, type Search } from "../files/searchQuery";
import { formatWhen, initials, shownKind, type Kind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { go } from "../router";
import { useDrive } from "../state";

/** How long after a key the files are asked for, and how many lines of each kind show. */
const TYPED_WAIT_MS = 150;
const SEARCHES_SHOWN = 5;
const FILES_SHOWN = 5;

type Asked = Search & { rest?: string[] };
/** What a word typed may become: a kind of file, or a person whose files they made. */
type Hint = { kind: string } | { who: "me" | { id: string }; name: string };

/** A search in one folder: it names the folder by its ID, which tells no one anything later. */
const ofFolder = (text: string) => /(^|\s)parent:(?!sharedWithMe\b)/.test(text);

export function SearchBox({ initial }: { initial: string }) {
  const { about, openDialog } = useDrive();
  const root = about.rootFolderId;
  const actions = useActions();
  const [search, setSearch] = useState<Asked>(() => boxed(parseSearch(initial, root)));
  const [open, setOpen] = useState(false);
  const [recent, setRecent] = useState<string[]>([]);
  const [files, setFiles] = useState<DriveFile[]>([]);
  const [found, setFound] = useState<Person[]>([]);
  const [at, setAt] = useState(-1);
  const form = useRef<HTMLFormElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const fold = useRef<HTMLButtonElement>(null);
  useEffect(() => setSearch(boxed(parseSearch(initial, root))), [initial, root]);
  // A search kept among those lately made however it was asked — the box, its window or an address — as the original keeps them.
  useEffect(() => {
    if (initial.trim() && !ofFolder(initial)) void api.keepSearch(initial.trim()).catch(() => undefined);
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
  const asked = useMemo(() => writeSearch(search, root), [search, root]);
  // The files whose names hold the words typed, of what the chips ask.
  useEffect(() => {
    setAt(-1);
    const words = typed.trim().split(/\s+/).filter((word) => word && !/^-|:/.test(word));
    // Chips alone ask too: the files they find, as the original lists them under its chips.
    if (!open || (!words.length && !asked)) return (setFiles([]), setFound([]));
    let live = true;
    const later = window.setTimeout(() => {
      const base = ["trashed = false"];
      const rest = searchTerms(writeSearch({ ...search, words: "" }, root), base);
      const names = words.map((word) => `name contains ${quoted(word.replace(/"/g, ""))}`);
      api.suggest([...base, ...rest, ...names].join(" and "), FILES_SHOWN).then((answer) => live && setFiles(answer.files), () => live && setFiles([]));
      const last = words[words.length - 1];
      if (last) api.people(last).then((answer) => live && setFound(answer.people), () => live && setFound([]));
      else setFound([]);
    }, TYPED_WAIT_MS);
    return () => {
      live = false;
      window.clearTimeout(later);
    };
  }, [asked, open]); // eslint-disable-line react-hooks/exhaustive-deps

  const wanted = typed.trim().toLowerCase();
  const searches = recent.filter((text) => !ofFolder(text)).filter((text) => !wanted || (text.toLowerCase().startsWith(wanted) && text.toLowerCase() !== wanted)).slice(0, SEARCHES_SHOWN);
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
      if (typeof hint.who === "object") names.set(hint.who.id, hint.name);
      setSearch({ ...search, words, people: [...(search.people ?? []), { who: hint.who, as: "creator" }] });
    }
    input.current?.focus();
  };
  // Taken by Tab: the first a word may become, else the rest of a search made before.
  const first = hints[0];
  const firstSaid = first ? hinted(first) : "";
  const ghost = first
    ? (firstSaid.toLowerCase().startsWith(word) ? firstSaid.slice(word.length) : "")
    : wanted && typed === typed.trimStart() && searches.length ? searches[0].slice(typed.length) : "";
  const lines: (() => void)[] = [...searches.map((text) => () => run(text)), ...files.map((file) => () => (setOpen(false), actions.open(file)))];

  const show = () => {
    if (open) return;
    setOpen(true);
    api.searches().then((answer) => setRecent(answer.searches), () => undefined);
  };
  const run = (text: string) => {
    if (!text.trim()) return;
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
      setSearch(boxed(parseSearch(writeSearch({ ...search, words: typed + ghost }, root), root)));
    } else if (event.key === "Escape" && open) {
      event.stopPropagation();
      setOpen(false);
      // Folded again where the window is narrow, the magnifier keeps the keys.
      if (!asked) window.setTimeout(() => fold.current?.checkVisibility() && fold.current.focus());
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
      {/* Where the window is narrow, as the Google apps' phone screens: the box folds to its magnifier till it is pressed. */}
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
            onFocus={show}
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
            {searches.map((text, index) => (
              <div key={`searched ${text}`} id={`drive-search-${index}`} role="option" aria-selected={at === index} className={`search-row${at === index ? " on" : ""}`} onClick={() => run(text)}>
                <Icon name="search" size={18} />
                <span className="grow file-name">{marked(text, wanted ? [wanted] : [])}</span>
                <button
                  type="button"
                  className="icon-button small"
                  aria-label={t("search.forget", { text })}
                  onClick={(event) => {
                    event.stopPropagation();
                    void api.forgetSearch(text).then(() => setRecent(recent.filter((other) => other !== text)), () => undefined);
                  }}
                >
                  <Icon name="close" size={14} />
                </button>
              </div>
            ))}
            {files.map((file, place) => {
              const index = searches.length + place;
              return (
                <div key={file.id} id={`drive-search-${index}`} role="option" aria-selected={at === index} className={`search-row search-file${at === index ? " on" : ""}`} onClick={lines[index]}>
                  <KindIcon kind={shownKind(file)} color={file.folderColorRgb} shared={file.shared} size={16} />
                  <span className="grow search-said">
                    <span className="file-name">{marked(file.name, wanted.split(/\s+/))}</span>
                    {/* Its owner by name, the person's own too, as the original's. */}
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

/** A search as the box holds it: what is asked of names alone, and the operators with no chip, stay among its words as typed. */
function boxed(search: Asked): Asked {
  const { rest, title, ...others } = search;
  return { ...others, words: [title ? `title:"${title}"` : "", ...(rest ?? []), search.words].filter(Boolean).join(" ") };
}

/** A name with what was typed marked: each word where it starts one. */
function marked(name: string, words: string[]): ReactNode {
  const looked = words.filter(Boolean).map((word) => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  if (!looked.length) return name;
  const parts = name.split(new RegExp(`((?<![\\p{L}\\p{N}])(?:${looked.join("|")}))`, "giu"));
  return parts.map((part, index) => (index % 2 ? <b key={index}>{part}</b> : part));
}

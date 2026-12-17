// Tools › Citations, as the original's side sheet: the document's sources
// in a citation style, each cited where the caret is, edited or deleted, and
// the works cited put in; a source added or edited by hand, its fields as
// the original asks them for its type and how it was reached. One who only
// reads the document sees its sources and their style, as the original's
// viewer, and changes none of them (`reading`). The sources
// are the word processor's, kept in the document as Word keeps them; a type
// Word has no name for is kept as Word's Misc. The original's search for a
// source (an ISBN, a web address) is a search of Google's and isn't here.
import { useCallback, useEffect, useState } from "react";
import { ArrowLeftIcon, CloseIcon, MoreVerticalIcon, PlusIcon, QuoteIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "./i18n";
import { saidOf } from "./refusals";

type Control = { execute: (command: string, parameters?: object) => Promise<unknown> };
/** A source as the word processor keeps it (references.sources). */
type Source = Record<"tag" | "kind" | "author" | "corporate" | "editor" | "title" | "journal" | "publisher" | "city" | "year" | "month" | "day"
  | "edition" | "volume" | "issue" | "pages" | "url" | "doi" | "accessed", string>;
type Field = Exclude<keyof Source, "tag" | "kind" | "author" | "corporate" | "editor">;
type Person = { role: "author" | "editor"; first: string; middle: string; last: string; organization: boolean };

const styles: { style: string; label: MessageKey }[] = [
  { style: "MLA", label: "cite.mla" }, { style: "APA", label: "cite.apa" }, { style: "Chicago", label: "cite.chicago" },
];
/** The original's types, by the name Word keeps each under. */
const kinds: { kind: string; label: MessageKey }[] = [
  { kind: "Book", label: "cite.book" }, { kind: "BookSection", label: "cite.bookSection" }, { kind: "InternetSite", label: "cite.website" },
  { kind: "JournalArticle", label: "cite.journal" }, { kind: "ArticleInAPeriodical", label: "cite.newspaper" }, { kind: "Film", label: "cite.film" },
  { kind: "Misc", label: "cite.other" },
];
const ways: { way: string; label: MessageKey }[] = [{ way: "print", label: "cite.print" }, { way: "web", label: "cite.web" }, { way: "database", label: "cite.database" }];
/** What the original asks for of each type, as far as the word processor keeps it. */
const asked: Record<string, [Field, MessageKey][]> = {
  Book: [["title", "cite.title"], ["publisher", "cite.publisher"], ["year", "cite.year"], ["city", "cite.city"], ["edition", "cite.edition"], ["volume", "cite.volume"]],
  BookSection: [["title", "cite.sectionTitle"], ["journal", "cite.bookTitle"], ["publisher", "cite.publisher"], ["year", "cite.year"], ["pages", "cite.pages"],
    ["edition", "cite.edition"], ["volume", "cite.volume"]],
  InternetSite: [["title", "cite.title"], ["publisher", "cite.publisher"], ["year", "cite.year"]],
  JournalArticle: [["title", "cite.articleTitle"], ["journal", "cite.journalTitle"], ["volume", "cite.volume"], ["issue", "cite.issue"], ["pages", "cite.pages"], ["year", "cite.year"]],
  ArticleInAPeriodical: [["title", "cite.articleTitle"], ["journal", "cite.newspaperTitle"], ["day", "cite.day"], ["month", "cite.month"], ["year", "cite.year"],
    ["city", "cite.city"], ["edition", "cite.edition"], ["issue", "cite.issue"], ["pages", "cite.pages"]],
  Film: [["title", "cite.title"], ["publisher", "cite.studio"], ["year", "cite.year"], ["edition", "cite.edition"]],
  Misc: [["title", "cite.title"], ["journal", "cite.container"], ["publisher", "cite.publisher"], ["day", "cite.day"], ["month", "cite.month"], ["year", "cite.year"],
    ["edition", "cite.edition"], ["city", "cite.city"], ["issue", "cite.issue"], ["pages", "cite.pages"], ["volume", "cite.volume"]],
};
const reached: Record<string, [Field, MessageKey][]> = {
  print: [],
  web: [["url", "cite.url"], ["accessed", "cite.accessed"]],
  database: [["doi", "cite.doi"], ["url", "cite.url"], ["accessed", "cite.accessed"]],
};

const nobody = (): Person => ({ role: "author", first: "", middle: "", last: "", organization: false });
/** Word's list of names, "Last, First Middle; …", as people. */
const peopleOf = (names: string, role: Person["role"]): Person[] => names.split(";").map((name) => name.trim()).filter(Boolean).map((name) => {
  const [last, rest = ""] = name.split(",").map((part) => part.trim());
  const [first = "", ...middle] = rest.split(/\s+/).filter(Boolean);
  return { role, first, middle: middle.join(" "), last, organization: false };
});
const namesOf = (people: Person[], role: Person["role"]) => people.filter((one) => one.role === role && !one.organization && (one.last || one.first))
  .map((one) => `${one.last}, ${[one.first, one.middle].filter(Boolean).join(" ")}`.replace(/, $/, "")).join("; ");
const blank = (): Source => ({ tag: "", kind: "Book", author: "", corporate: "", editor: "", title: "", journal: "", publisher: "", city: "", year: "", month: "", day: "",
  edition: "", volume: "", issue: "", pages: "", url: "", doi: "", accessed: "" });
const wayOf = (source: Source) => (source.doi ? "database" : source.url ? "web" : "print");

export function CitationsPanel({ control, reading = false, onClose }: { control: Control; reading?: boolean; onClose: () => void }) {
  const [style, setStyle] = useState("MLA");
  const [sources, setSources] = useState<Source[] | null>(null);
  const [failed, setFailed] = useState("");
  /** Whether another organization, or one as an editor, was asked for and said no to. */
  const [crowded, setCrowded] = useState(false);
  const [editing, setEditing] = useState<{ source: Source; way: string; people: Person[] } | null>(null);
  const [menu, setMenu] = useState<string | null>(null);
  const run = useCallback(async <T,>(command: string, parameters: object = {}) => (await control.execute(command, parameters)) as T, [control]);
  const load = useCallback(() => {
    run<{ style: string }>("references.citationStyle").then(({ style: now }) => setStyle(styles.find((one) => now.startsWith(one.style))?.style ?? "MLA"), () => undefined);
    run<Source[]>("references.sources").then(setSources, (error: unknown) => setFailed(saidOf(error)));
  }, [run]);
  useEffect(load, [load]);
  const act = (work: Promise<unknown>) => work.then(load, (error: unknown) => setFailed(saidOf(error)));
  const restyle = (to: string) => (setStyle(to), void act(run("references.citationStyle", { style: to })));
  const keep = () => {
    if (!editing) return;
    const { source, way, people } = editing;
    const kept: Partial<Source> = { ...source, author: namesOf(people, "author"), editor: namesOf(people, "editor"),
      corporate: people.find((one) => one.organization)?.first ?? "" };
    // What another way of reaching it asks for isn't kept with the way chosen.
    for (const [field] of Object.values(reached).flat()) if (!reached[way].some(([asks]) => asks === field)) kept[field] = "";
    if (!kept.tag) delete kept.tag;
    // The form stays, with what was written, where the word processor wouldn't have it.
    setFailed("");
    void run("references.sources", { add: kept }).then(() => (setEditing(null), load()), (error: unknown) => setFailed(saidOf(error)));
  };
  if (editing) {
    const { source, way, people } = editing;
    const set = (changed: Partial<typeof editing>) => (setFailed(""), setCrowded(false), setEditing({ ...editing, ...changed }));
    // Word keeps one organization with a source, as its author: another, or one as its editor, is said no to as it is chosen.
    const setPerson = (at: number, changed: Partial<Person>) => {
      const next = people.map((one, n) => (n === at ? { ...one, ...changed } : one));
      const organizations = next.filter((one) => one.organization);
      if (organizations.length > 1 || organizations.some((one) => one.role === "editor")) return setCrowded(true);
      set({ people: next });
    };
    const fields = [...(asked[source.kind] ?? asked.Misc), ...(way ? reached[way] : [])];
    return (
      <aside className="comments citations" aria-label={t("cite.add")}>
        <div className="comments-head">
          <button className="round small" aria-label={t("cite.back")} title={t("cite.back")} onClick={() => (setFailed(""), setCrowded(false), setEditing(null))}><ArrowLeftIcon /></button>
          <h2>{source.tag ? t("cite.edit") : t("cite.add")}</h2>
          <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
        </div>
        <label className="cite-field">
          <span>{t("cite.type")}</span>
          <select value={source.kind} onChange={(event) => set({ source: { ...source, kind: event.target.value } })}>
            {kinds.map(({ kind, label }) => <option key={kind} value={kind}>{t(label)}</option>)}
          </select>
        </label>
        <label className="cite-field">
          <span>{t("cite.way")}</span>
          <select value={way} onChange={(event) => set({ way: event.target.value })}>
            {!way && <option value="" />}
            {ways.map(({ way: one, label }) => <option key={one} value={one}>{t(label)}</option>)}
          </select>
        </label>
        {!way ? <p className="cite-empty">{t("cite.chooseWay")}</p> : (
          <>
            <h3 className="cite-group">{t("cite.contributors")}</h3>
            {people.map((one, at) => (
              <div key={at} className="cite-person">
                <select aria-label={t("cite.role")} value={one.role} onChange={(event) => setPerson(at, { role: event.target.value as Person["role"] })}>
                  <option value="author">{t("cite.author")}</option>
                  <option value="editor">{t("cite.editor")}</option>
                </select>
                {one.organization ? (
                  <input aria-label={t("cite.organizationName")} placeholder={t("cite.organizationName")} value={one.first} onChange={(event) => setPerson(at, { first: event.target.value })} />
                ) : (
                  <div className="cite-names">
                    <input aria-label={t("cite.first")} placeholder={t("cite.first")} value={one.first} onChange={(event) => setPerson(at, { first: event.target.value })} />
                    <input aria-label={t("cite.middle")} placeholder={t("cite.middle")} value={one.middle} onChange={(event) => setPerson(at, { middle: event.target.value })} />
                    <input aria-label={t("cite.last")} placeholder={t("cite.last")} value={one.last} onChange={(event) => setPerson(at, { last: event.target.value })} />
                  </div>
                )}
                <label className="check-line"><input type="checkbox" checked={one.organization} onChange={(event) => setPerson(at, { organization: event.target.checked })} />{t("cite.organization")}</label>
              </div>
            ))}
            {crowded && <p className="compare-failed" role="alert">{t("cite.oneOrganization")}</p>}
            <button className="cite-more" onClick={() => set({ people: [...people, nobody()] })}><PlusIcon size={18} />{t("cite.contributor")}</button>
            {fields.map(([field, label]) => (
              <label key={field} className="cite-field">
                <span>{t(label)}</span>
                <input value={source[field]} onChange={(event) => set({ source: { ...source, [field]: event.target.value } })} />
              </label>
            ))}
          </>
        )}
        {failed && <p className="compare-failed" role="alert">{failed}</p>}
        <button className="pill primary cite-foot" disabled={!way || !source.title.trim()} onClick={keep}>{source.tag ? t("cite.save") : t("cite.add")}</button>
      </aside>
    );
  }
  const shown = (source: Source) => [source.author.split(";")[0]?.trim() || source.corporate, source.title].filter(Boolean);
  return (
    <aside className="comments citations" aria-label={t("tools.citations")}>
      <div className="comments-head">
        <QuoteIcon size={18} />
        <h2>{t("tools.citations")}</h2>
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
      <select className="cite-style" aria-label={t("cite.style")} value={style} disabled={reading} onChange={(event) => restyle(event.target.value)}>
        {styles.map(({ style: one, label }) => <option key={one} value={one}>{t(label)}</option>)}
      </select>
      <button className="cite-add" disabled={reading} onClick={() => setEditing({ source: blank(), way: "", people: [nobody()] })}><PlusIcon size={18} />{t("cite.add")}</button>
      {failed && <p className="compare-failed" role="alert">{failed}</p>}
      {sources?.length === 0 && (
        <div className="cite-none">
          <strong>{t("cite.none")}</strong>
          <p>{t("cite.noneWhy")}</p>
        </div>
      )}
      {sources?.map((source) => {
        const [who, title] = shown(source);
        return (
          <div key={source.tag} className="cite-card">
            <span className="cite-line">{who && `${who}. `}<i>{title ?? who}</i></span>
            {!reading && <>
            <button className="cite-cite" onClick={() => void act(run("references.citation", { tag: source.tag }))}>{t("cite.cite")}</button>
            <button className="round small" aria-label={t("cite.options")} aria-haspopup="menu" aria-expanded={menu === source.tag}
              onClick={() => setMenu(menu === source.tag ? null : source.tag)}><MoreVerticalIcon size={18} /></button>
            {menu === source.tag && (
              <div className="cite-menu" role="menu">
                <button role="menuitem" onClick={() => (setMenu(null), setEditing({ source: { ...blank(), ...source }, way: wayOf(source),
                  people: [...peopleOf(source.author, "author"), ...peopleOf(source.editor, "editor"),
                    ...(source.corporate ? [{ ...nobody(), first: source.corporate, organization: true }] : [])].concat(source.author || source.editor || source.corporate ? [] : [nobody()]) }))}>
                  {t("cite.editLine")}
                </button>
                <button role="menuitem" onClick={() => (setMenu(null), void act(run("references.sources", { remove: source.tag })))}>{t("cite.delete")}</button>
              </div>
            )}
            </>}
          </div>
        );
      })}
      {Boolean(sources?.length) && !reading && (
        <button className="pill primary cite-foot" onClick={() => void act(run("references.bibliography"))}>{t(style === "MLA" ? "cite.worksCited" : "cite.bibliography")}</button>
      )}
    </aside>
  );
}

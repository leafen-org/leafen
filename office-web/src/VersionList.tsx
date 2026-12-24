// The list at the side of an editor's version history: the versions shown —
// all, those with a name, those approvals are of — newest first by day, each
// stretch of work folded under its newest, and on a card the version's name or
// time, whether it is the current one, who saved it and whether it is kept
// forever. The chosen card's name is written in place.
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { CaretDownIcon, CaretRightIcon, MoreVerticalIcon } from "@leafen/shared-web/icons";
import { fromStart } from "@leafen/shared-web/readingSides";
import { entered } from "./entered";
import { t, type MessageKey } from "./i18n";
import { approvedVersions, dayOf, stretches, versionNameLongest, whenOf, type Version } from "./versions";

type Shown = "all" | "named" | "approvals";
const choices: { shown: Shown; label: MessageKey }[] = [
  { shown: "all", label: "versions.all" },
  { shown: "named", label: "versions.named" },
  { shown: "approvals", label: "versions.approvals" },
];

// A person's colour in the list, the same each time, from the palette.
const colours = ["var(--kind-word)", "var(--kind-excel)", "var(--kind-powerpoint)", "var(--kind-hangul)", "var(--kind-pdf)", "var(--kind-video)", "var(--kind-audio)"];
export function colourOf(name: string): string {
  let sum = 0;
  for (const letter of name) sum = (sum * 31 + letter.codePointAt(0)!) >>> 0;
  return colours[sum % colours.length];
}

export function VersionList({ fileId, versions, chosen, naming, language, highlight, onHighlight, unchanged, onUnchanged, onChoose, onMenu, onName, onFailed }: {
  fileId: string;
  /** Oldest first, as the drive gives them; null until it has. */
  versions: Version[] | null;
  chosen: string | null;
  /** The version whose name is being written, from its menu. */
  naming: string | null;
  language: string;
  /** Whether what changed in a version is marked on it. */
  highlight: boolean;
  onHighlight: (on: boolean) => void;
  /** Whether a workbook's version shows the rows nothing changed in; undefined for another kind of file, which has no such choice. */
  unchanged?: boolean;
  onUnchanged?: (on: boolean) => void;
  onChoose: (id: string) => void;
  onMenu: (version: Version, x: number, y: number) => void;
  /** The name written for a version, "" for none; null where it was given up. */
  onName: (version: Version, name: string | null) => void;
  onFailed: (error: unknown) => void;
}) {
  const [shown, setShown] = useState<Shown>("all");
  const [approved, setApproved] = useState<Set<string> | null>(null);
  useEffect(() => {
    if (shown !== "approvals" || !versions) return;
    let live = true;
    approvedVersions(fileId, versions).then((found) => live && setApproved(found), (error: unknown) => live && onFailed(error));
    return () => {
      live = false;
    };
  }, [shown, fileId, versions, onFailed]);
  // The stretches of work unfolded, by their newest version.
  const [unfolded, setUnfolded] = useState<ReadonlySet<string>>(new Set());
  const fold = (id: string) =>
    setUnfolded((now) => {
      const next = new Set(now);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const newest = versions?.at(-1)?.id;
  const days = useMemo(() => {
    const all = [...(versions ?? [])].reverse();
    const items = shown === "all" ? stretches(all)
      : all.filter((version) => (shown === "named" ? version.name || version.id === newest : approved?.has(version.id))).map((version) => ({ version, within: [] }));
    const out: { day: string; items: ReturnType<typeof stretches> }[] = [];
    for (const item of items) {
      const day = dayOf(item.version.modifiedTime, language);
      if (out.at(-1)?.day === day) out.at(-1)!.items.push(item);
      else out.push({ day, items: [item] });
    }
    return out;
  }, [versions, shown, approved, newest, language]);
  const card = (version: Version, unfolds: boolean, within = false) => {
    const when = whenOf(version.modifiedTime, language);
    const who = version.lastModifyingUser?.displayName || version.lastModifyingUser?.emailAddress || "";
    const isChosen = version.id === chosen;
    return (
      <div key={version.id} className={`version-card${isChosen ? " chosen" : ""}${within ? " within" : ""}`} role="button" tabIndex={0}
        aria-pressed={isChosen} onClick={() => onChoose(version.id)}
        onKeyDown={(event) => event.key === "Enter" && event.target === event.currentTarget && onChoose(version.id)}>
        {unfolds && (
          <button className="round small version-fold" aria-expanded={unfolded.has(version.id)} aria-label={t("versions.detailed")} title={t("versions.detailed")}
            onClick={(event) => (event.stopPropagation(), fold(version.id))}>
            {unfolded.has(version.id) ? <CaretDownIcon size={16} /> : <CaretRightIcon size={16} />}
          </button>
        )}
        <div className="version-line">
          {isChosen
            ? <NameField key={version.name ?? ""} name={version.name ?? ""} when={when} writing={naming === version.id} onDone={(name) => onName(version, name)} />
            : <strong>{version.name || when}</strong>}
          <button className="round small" aria-label={t("home.more")} onClick={(event) => (event.stopPropagation(), onMenu(version, fromStart(fromStart(event.clientX) - 200), event.clientY + 8))}>
            <MoreVerticalIcon />
          </button>
        </div>
        {version.name && <div className="muted small">{when}</div>}
        {version.id === newest && <div className="muted small">{t("versions.current")}</div>}
        <div className="version-who"><span className="version-dot" style={{ background: colourOf(who) }} />{who}</div>
        {version.keepForever && <div className="muted small">{t("versions.keptForever")}</div>}
      </div>
    );
  };
  return (
    <aside className="versions-list" aria-label={t("editor.versions")}>
      <h2>{t("editor.versions")}</h2>
      <span className="select versions-shown">
        <select value={shown} aria-label={t("versions.shown")} onChange={(event) => setShown(event.target.value as Shown)}>
          {choices.map((choice) => <option key={choice.shown} value={choice.shown}>{t(choice.label)}</option>)}
        </select>
        <CaretDownIcon size={16} />
      </span>
      {(versions === null || (shown === "approvals" && !approved)) && <p className="muted">{t("app.loading")}</p>}
      {shown === "approvals" && approved && !days.length && (
        <div className="versions-none">
          <p>{t("versions.noApprovals")}</p>
        </div>
      )}
      {days.map(({ day, items }) => (
        <section key={day}>
          <h3 className="period">{day}</h3>
          {items.map(({ version, within }) => (
            <div key={version.id}>
              {card(version, within.length > 0)}
              {unfolded.has(version.id) && within.map((earlier) => card(earlier, false, true))}
            </div>
          ))}
        </section>
      ))}
      <div className="versions-choices">
        <label className="versions-highlight">
          <input type="checkbox" checked={highlight} onChange={(event) => onHighlight(event.target.checked)} />
          {t("versions.highlight")}
        </label>
        {unchanged !== undefined && (
          <label>
            <input type="checkbox" checked={unchanged} onChange={(event) => onUnchanged?.(event.target.checked)} />
            {t("versions.unchangedRows")}
          </label>
        )}
      </div>
    </aside>
  );
}

/**
 * A version's name written in place of its time, its lines as many as its words take: Enter or leaving it names the
 * version, Escape leaves it as it was.
 */
function NameField({ name, when, writing, onDone }: { name: string; when: string; writing: boolean; onDone: (name: string | null) => void }) {
  const [text, setText] = useState(name || when);
  const field = useRef<HTMLTextAreaElement>(null);
  const left = useRef(false);
  // As high as its lines: none of the name is hidden in the card.
  useLayoutEffect(() => {
    const box = field.current;
    if (!box) return;
    box.style.height = "auto";
    box.style.height = `${box.scrollHeight}px`;
  }, [text]);
  useEffect(() => {
    if (!writing) return;
    field.current?.focus();
    field.current?.select();
  }, [writing]);
  const done = () => {
    if (left.current) return;
    const written = text.trim();
    // Left as it was, the time it showed isn't a name.
    if (written === (name || when)) return onDone(null);
    onDone(written);
  };
  return (
    <textarea ref={field} className="version-name" rows={1} value={text} maxLength={versionNameLongest} aria-label={t("versions.name")}
      onClick={(event) => event.stopPropagation()} onChange={(event) => setText(event.target.value.replace(/\n/gu, " "))} onBlur={done}
      onKeyDown={(event) => {
        event.stopPropagation();
        // A name is one line: Enter names the version, and puts none in.
        if (event.key === "Enter") event.preventDefault();
        if (entered(event)) event.currentTarget.blur();
        if (event.key === "Escape") {
          left.current = true;
          setText(name || when);
          event.currentTarget.blur();
          left.current = false;
          onDone(null);
        }
      }} />
  );
}

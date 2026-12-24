// The shortcuts of an editor, in the Keyboard shortcuts window: a search over
// them, a heading for each part, and each shortcut's keys as keycaps. Its rows
// are the keys this editor answers: those its menus show, and in the file the
// engine's own (engine-keys.json, made of the command table) — the document is
// the engine's, as the user chose (2026-12-12), so its keys are Word's, Excel's
// and PowerPoint's — each part a menu of the bar's, or Navigation and Comments.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useMemo, useState } from "react";
import { OpenInNewIcon, CloseIcon, SearchIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "../i18n";
import type { HomeKind } from "../kinds";
import { onMac } from "./keys";
import { foldKeys } from "./MenusFold";
import { sheetMenus } from "./sheets";
import { slideMenus } from "./slides";
import { hangulMenus } from "./hangul";
import { linesOf, type Line, type Menu } from "./types";
import { nowhere } from "./here";
import { wordMenus } from "./word";
import engineKeys from "./engine-keys.json";

/** The office's guide, where its shortcuts are told. */
const guide = "https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md#keyboard-shortcuts";

const menus: Partial<Record<HomeKind, Menu[]>> = { document: wordMenus, spreadsheets: sheetMenus, presentation: slideMenus };
const engines: Partial<Record<HomeKind, keyof typeof engineKeys>> = { document: "docx", spreadsheets: "xlsx", presentation: "pptx" };
type Row = { label: string; keys: string };

/** Keys the browser or the computer takes before the page has them — a new tab, and on a Mac hiding, minimizing and quitting the browser —, and one that does nothing there (sheets.ts), so not told as a document's. */
const taken = new Set(["Mod+T", "Mod+N", "Mod+W", ...(onMac ? ["Mod+H", "Mod+M", "Mod+Q", "Ctrl+H"] : [])]);

/** The same keys written either way (Cmd or Mod, the modifiers in any order) as one. */
const same = (keys: string) => {
  const parts = keys.split("+").map((part) => (part === "Cmd" ? "Mod" : part || "+"));
  const key = parts.pop() ?? "";
  return [...parts.sort(), key.toUpperCase()].join("+");
};

/** The lines with a shortcut, those under others too. */
const keyed = (lines: Line[]): { label: string; keys: string }[] =>
  lines.flatMap((line) => (line === "line" ? [] : [...(line.keys ? [{ label: line.text ?? t(line.label), keys: line.keys }] : []), ...keyed(linesOf(line.sub, nowhere))]));

/** A key as its cap says it: ⌘, Shift, Option, a letter. */
const caps: Record<string, [mac: string, other: string]> = {
  Mod: ["⌘", "Ctrl"], Cmd: ["⌘", "Ctrl"], Ctrl: ["Ctrl", "Ctrl"], Alt: ["Option", "Alt"], Shift: ["Shift", "Shift"],
  Up: ["↑", "↑"], Down: ["↓", "↓"], Left: ["←", "←"], Right: ["→", "→"], PageUp: ["Pg-Up", "Pg-Up"], PageDown: ["Pg-Down", "Pg-Down"], Escape: ["Esc", "Esc"],
};
const capsOf = (keys: string) => keys.split("+").map((part) => part || "+").map((part) => (part === "Space" ? t("keys.space") : caps[part]?.[onMac ? 0 : 1] ?? part));

export function KeysWindow({ kind, onClose }: { kind: HomeKind; onClose: () => void }) {
  const [query, setQuery] = useState("");
  const parts = useMemo(() => {
    const english = !document.documentElement.lang.startsWith("ko");
    const seen = new Set<string>();
    const fresh = (row: Row) => !taken.has(same(row.keys)) && !seen.has(same(row.keys)) && Boolean(seen.add(same(row.keys)));
    const byPart = new Map<string, Row[]>();
    const order: string[] = [];
    const put = (part: string, rows: Row[]) => {
      if (!byPart.has(part)) (byPart.set(part, []), order.push(part));
      byPart.get(part)!.push(...rows.filter(fresh));
    };
    // A Hangul file's menus list its editor's keys, the studio's own (hangul.ts).
    const hangul = kind === "hwp";
    for (const { label, lines } of (hangul ? hangulMenus({ korean: !english, hwpx: true }) : menus[kind]) ?? []) {
      // The page's own ⌘F (FindBox.tsx) and the right button's menu by its keys (context/), which no menu line carries,
      // with the Edit menu's; the toolbar's arrow folding the menus (MenusFold.tsx) with the View menu's.
      const own = label === "menu.edit" ? [{ label: t("find.find"), keys: "Mod+F" }, { label: t("context.open"), keys: "Mod+Shift+\\" }]
        : label === "menu.view" && foldKeys ? [{ label: t("menu.hideMenus"), keys: foldKeys }] : [];
      put(label, [...(hangul ? [] : own), ...keyed(lines)]);
      // Navigation after Edit, and Comments after Insert.
      if (label === "menu.edit") put("keys.navigate", []);
      if (label === "menu.insert") put("keys.comments", []);
    }
    const engine = engines[kind];
    for (const command of engine ? engineKeys[engine] : []) {
      put(command.part, command.keys.map((keys) => ({ label: english ? command.en : command.ko, keys })));
    }
    // One line for each name, its other keys after 'or': Save ⌘S or Shift F12.
    const joined = (rows: Row[]) => [...rows.reduce((lines, row) => lines.set(row.label, [...(lines.get(row.label) ?? []), row.keys]), new Map<string, string[]>())]
      .map(([label, keys]) => ({ label, keys }));
    return order.map((label) => ({ label, rows: joined(byPart.get(label) ?? []) })).filter(({ rows }) => rows.length);
  }, [kind]);
  const wanted = query.trim().toLocaleLowerCase();
  const shown = parts.map((part) => ({ ...part, rows: part.rows.filter((row) => !wanted || row.label.toLocaleLowerCase().includes(wanted)) })).filter(({ rows }) => rows.length);
  return (
    <div className="scrim" onClick={onClose}>
      <div className="dialog keys-window" role="dialog" aria-modal="true" aria-labelledby="keys-title" onClick={(event) => event.stopPropagation()} onKeyDown={(event) => event.key === "Escape" && onClose()}>
        <div className="keys-head">
          <h2 id="keys-title">{t("menu.shortcuts")}</h2>
          <button className="round" aria-label={t("keys.close")} title={t("keys.close")} onClick={onClose}><CloseIcon /></button>
        </div>
        <label className="keys-search">
          <SearchIcon size={20} />
          <input autoFocus type="text" placeholder={t("fonts.search")} aria-label={t("fonts.search")} value={query} onChange={(event) => setQuery(event.target.value)} />
        </label>
        <div className="keys-list">
          {shown.length ? shown.map(({ label, rows }) => (
            <section key={label}>
              <h3>{t(label as MessageKey)}</h3>
              {rows.map((row) => (
                <div key={row.label} className="keys-row">
                  <span>{row.label}</span>
                  <span className="keys-caps">
                    {row.keys.map((keys, at) => (
                      <span key={keys} className="keys-one">
                        {at > 0 && <span className="keys-or">{t("keys.or")}</span>}
                        {capsOf(keys).map((cap, n) => <kbd key={n}>{cap}</kbd>)}
                      </span>
                    ))}
                  </span>
                </div>
              ))}
            </section>
          )) : <p className="keys-none">{sentencePlaces({ query: <b>{query}</b> }, (at) => t("keys.noneFor", at))}</p>}
        </div>
        {/* The window ends in a line to all the shortcuts: Leafen's guide. */}
        <a className="keys-all" href={guide} target="_blank" rel="noreferrer noopener"><OpenInNewIcon size={18} />{t("keys.all")}</a>
      </div>
    </div>
  );
}

// The font list's More fonts, as the original's window: the library searched
// and filtered by script and kind, sorted by use or by name, and the person's
// own fonts beside it; Done adds the ticked ones to every editor's font list.
import { useMemo, useState } from "react";
import { CaretDownIcon, CloseIcon, SearchIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "./i18n";
import { keepMyFonts, kinds, library, myFonts, scripts, type Kind, type Script } from "./menus/fontLibrary";

export function FontsWindow({ onClose }: { onClose: () => void }) {
  const [was] = useState(myFonts);
  const [mine, setMine] = useState(was);
  const [words, setWords] = useState("");
  const [script, setScript] = useState<Script | "">("");
  const [kind, setKind] = useState<Kind | "">("");
  const [order, setOrder] = useState<"use" | "name">("use");
  const shown = useMemo(() => {
    const sought = words.trim().toLowerCase();
    const found = library.filter(([name, of, like]) => (!script || of === script) && (!kind || like === kind) && name.toLowerCase().includes(sought));
    return order === "name" ? [...found].sort(([one], [other]) => one.localeCompare(other)) : found;
  }, [words, script, kind, order]);
  const tick = (name: string) => setMine((now) => (now.includes(name) ? now.filter((one) => one !== name) : [...now, name]));
  const changed = mine.length !== was.length || mine.some((name) => !was.includes(name));
  const done = () => (changed && keepMyFonts(mine), onClose());
  const picker = <V extends string>(label: MessageKey, value: V, set: (value: V) => void, options: [V, string][]) => (
    <label className="fonts-filter">
      <span>{t(label)}</span>
      <span className="select">
        <select value={value} onChange={(event) => set(event.target.value as V)}>
          {options.map(([one, said]) => <option key={one} value={one}>{said}</option>)}
        </select>
        <CaretDownIcon size={16} />
      </span>
    </label>
  );
  return (
    <div className="scrim">
      <form className="dialog fonts" role="dialog" aria-modal="true" aria-labelledby="fonts-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())} onSubmit={(event) => (event.preventDefault(), done())}>
        <h2 id="fonts-title">{t("fonts.title")}</h2>
        <div className="fonts-tools">
          <span className="fonts-search">
            <SearchIcon size={18} />
            <input value={words} aria-label={t("fonts.search")} placeholder={t("fonts.search")} autoFocus onChange={(event) => setWords(event.target.value)} />
            {words && <button type="button" className="round small" aria-label={t("fonts.clear")} title={t("fonts.clear")} onClick={() => setWords("")}><CloseIcon size={18} /></button>}
          </span>
          {picker("fonts.script", script, setScript, [["", t("fonts.allScripts")], ...scripts.map((one): [Script, string] => [one, t(`fonts.script.${one}` as MessageKey)])])}
          {picker("fonts.show", kind, setKind, [["", t("fonts.allFonts")], ...kinds.map((one): [Kind, string] => [one, t(`fonts.kind.${one}` as MessageKey)])])}
          {picker("fonts.sort", order, setOrder, [["use", t("fonts.byUse")], ["name", t("fonts.byName")]])}
          <span className="fonts-mine-title">{t("fonts.mine")}</span>
        </div>
        <div className="fonts-body">
          <ul className="fonts-list" aria-label={t("fonts.title")}>
            {shown.map(([name]) => (
              <li key={name}>
                <label>
                  <input type="checkbox" checked={mine.includes(name)} onChange={() => tick(name)} />
                  <span style={{ fontFamily: `"${name}", system-ui, sans-serif` }}>{name}</span>
                </label>
              </li>
            ))}
            {shown.length === 0 && <li className="fonts-none">{t("fonts.none")}</li>}
          </ul>
          <ul className="fonts-mine" aria-label={t("fonts.mine")}>
            {mine.map((name) => (
              <li key={name}>
                <span>{name}</span>
                <button type="button" className="round small" aria-label={t("fonts.remove", { name })} title={t("fonts.remove", { name })} onClick={() => tick(name)}>
                  <CloseIcon size={16} />
                </button>
              </li>
            ))}
          </ul>
        </div>
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="submit" className="pill primary" disabled={!changed}>{t("fonts.done")}</button>
        </div>
      </form>
    </div>
  );
}

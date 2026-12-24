// Insert › Smart chips › People, Files and Spaces, a list at the caret: under
// what is typed to find one by, the kind's list — people with their addresses,
// the drive's files lately opened, the channels the person is in —, the arrows
// and Enter to choose, Escape to leave. What is chosen goes in as the kind's
// chip (chipSources.ts).
import { useEffect, useRef, useState } from "react";
import { initials } from "@leafen/shared-web/initials";
import { ChannelIcon, FileIcon, SearchIcon } from "@leafen/shared-web/icons";
import { fromStart } from "@leafen/shared-web/readingSides";
import { entered } from "../entered";
import { t } from "../i18n";
import { homeOf, kindInfo } from "../kinds";
import { sources, type Chip, type ChipKind } from "./chipSources";

type Control = { uiInspect?: () => Promise<unknown> };

const heads: Record<ChipKind, "chips.people" | "chips.files" | "chips.spaces"> = { person: "chips.people", file: "chips.files", space: "chips.spaces" };
const nones: Record<ChipKind, "chips.noPeople" | "chips.noFiles" | "chips.noSpaces"> = { person: "chips.noPeople", file: "chips.noFiles", space: "chips.noSpaces" };

/** The words with what is typed at their start drawn bold. */
function marked(name: string, typed: string) {
  const at = typed ? name.toLowerCase().indexOf(typed.toLowerCase()) : -1;
  if (at < 0) return name;
  return <>{name.slice(0, at)}<b>{name.slice(at, at + typed.length)}</b>{name.slice(at + typed.length)}</>;
}

function mark(chip: Chip) {
  if (chip.kind === "person") return <span className="chip-face" aria-hidden>{initials(chip.name)}</span>;
  if (chip.kind === "space") return <ChannelIcon size={18} />;
  const home = chip.mimeType ? homeOf(chip.mimeType) : null;
  return home ? <span className={`kind-mark tiny kind-${home}`} aria-hidden>{kindInfo[home].mark}</span> : <FileIcon size={18} />;
}

export function ChipPicker({ kind, control, at, onPick, onClose }: {
  kind: ChipKind;
  control: Control;
  /** Where to open where the engine says nothing of its caret: by the cell pressed. */
  at?: { x: number; y: number } | null;
  onPick: (chip: Chip) => void;
  onClose: () => void;
}) {
  const [text, setText] = useState("");
  const [found, setFound] = useState<{ words: string; chips: Chip[] } | null>(null);
  const [lit, setLit] = useState(0);
  const [where, setWhere] = useState(() => (at ? { insetInlineStart: fromStart(at.x), top: at.y } : { insetInlineStart: Math.max(16, window.innerWidth / 2 - 170), top: 160 }));
  const field = useRef<HTMLInputElement>(null);

  // Under the caret, where the engine says where it is.
  useEffect(() => {
    void (async () => {
      const seen = (await control.uiInspect?.().catch(() => null)) as { caret?: { x: number; y: number; h: number } } | null;
      const canvas = document.querySelector<HTMLCanvasElement>(".office-stage canvas")?.getBoundingClientRect();
      const x = seen?.caret && canvas ? canvas.left + seen.caret.x : at?.x;
      const top = seen?.caret && canvas ? canvas.top + seen.caret.y + seen.caret.h + 4 : at?.y;
      if (x !== undefined && top !== undefined) setWhere({ insetInlineStart: Math.min(window.innerWidth - 356, Math.max(16, fromStart(x))), top: Math.min(window.innerHeight - 380, top) });
    })();
  }, [control, at]);
  useEffect(() => {
    const asked = new AbortController();
    const words = text.trim();
    const later = window.setTimeout(() => void sources[kind](words, asked.signal).then((chips) => {
      if (asked.signal.aborted) return;
      setFound({ words, chips });
      setLit(0);
    }), words ? 150 : 0);
    return () => {
      window.clearTimeout(later);
      asked.abort();
    };
  }, [kind, text]);

  const chips = found?.chips ?? [];
  const key = (event: React.KeyboardEvent) => {
    if (event.key === "Escape") return void (event.stopPropagation(), onClose());
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (chips.length) setLit((lit + (event.key === "ArrowDown" ? 1 : chips.length - 1)) % chips.length);
    } else if (entered(event) && chips[lit] && found?.words === text.trim()) {
      event.preventDefault();
      onPick(chips[lit]);
    }
  };
  return (
    <>
      <div className="link-over" onPointerDown={onClose} />
      <div className="link-box chip-box" role="dialog" aria-label={t(heads[kind])} style={where} onKeyDown={key}>
        <div className="link-field">
          <label>
            <SearchIcon size={18} />
            <input ref={field} autoFocus value={text} placeholder={t("chips.search")} aria-label={t("chips.search")} role="combobox" aria-expanded
              aria-controls="chip-rows" aria-activedescendant={chips[lit] ? `chip-row-${lit}` : undefined} onChange={(event) => setText(event.target.value)} />
          </label>
        </div>
        <div className="chip-head">{t(heads[kind])}</div>
        <div className="link-rows" role="listbox" id="chip-rows" aria-label={t(heads[kind])}>
          {chips.map((chip, n) => (
            <button key={`${chip.url}${n}`} id={`chip-row-${n}`} type="button" role="option" aria-selected={n === lit} className={`link-row chip-row${n === lit ? " lit" : ""}`}
              onPointerEnter={() => setLit(n)} onClick={() => onPick(chip)}>
              {mark(chip)}
              <span className="chip-words">
                <span>{marked(chip.name, text.trim())}</span>
                {chip.detail && <small>{chip.detail}</small>}
              </span>
            </button>
          ))}
          {found && !chips.length && <p className="chip-none">{t(nones[kind])}</p>}
        </div>
      </div>
    </>
  );
}

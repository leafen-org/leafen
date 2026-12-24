// The menus an app asks people to choose from: one or some of its own
// options, of what it offers for the words written (external), or of the
// workspace's people and channels.
import { useEffect, useRef, useState, type ReactNode } from "react";

import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { Under } from "../Under";
import { useKit } from "./context";
import { holds, type Element, type Group, type Option } from "./model";
import { plain } from "./Words";
import { calledBy } from "../peopleNames";
import { labelled, listed } from "../namesSaid";

type Item = { id: string; name: string; note?: string; icon?: ReactNode; option?: Option };
type Part = { label?: string; items: Item[] };

const itemOf = (option: Option): Item => ({ id: option.value ?? "", name: plain(option.text), note: plain(option.description) || undefined, option });

/** A select, of one or of some (multi_…). */
export function Choose({ block, element }: { block: string; element: Element }) {
  const kit = useKit();
  const { t } = kit;
  const [open, setOpen] = useState(false);
  const kind = (element.type ?? "").replace(/^multi_/, "");
  const multi = element.type?.startsWith("multi_") ?? false;
  const own = kind === "static_select" || kind === "external_select";
  const held = kit.state[block]?.[element.action_id ?? ""]?.[holds(element)];
  const all = kind === "users_select" ? kit.people : kit.channels;
  const item = (one: unknown): Item => (own ? itemOf(one as Option) : (all.find((choice) => choice.id === one) ?? { id: String(one), name: String(one) }));
  const chosen = (multi ? ((held as unknown[]) ?? []) : held ? [held] : []).map(item);
  const put = (items: Item[]) => {
    const values = items.map((one) => (own ? one.option : one.id));
    kit.hold(block, element, multi ? values : (values[0] ?? null));
  };
  const [full, setFull] = useState(false);
  const take = (one: Item) => {
    setFull(false);
    if (!multi) {
      put([one]);
      setOpen(false);
    } else if (chosen.some((other) => other.id === one.id)) put(chosen.filter((other) => other.id !== one.id));
    else if (chosen.length < (element.max_selected_items ?? Infinity)) put([...chosen, one]);
    // One past the most isn't taken: why is said where it was pressed.
    else setFull(true);
  };
  const words = plain(element.placeholder) || t(own ? "kitChoose" : kind === "users_select" ? "kitChoosePerson" : "kitChooseChannel");
  return (
    <span className="m-kit-choose">
      <button type="button" className="m-kit-select" aria-haspopup="listbox" aria-expanded={open} aria-label={chosen.length ? labelled(words, listed(chosen.map((one) => one.name))) : words} onClick={() => setOpen(!open)}>
        {multi && chosen.length > 0 ? (
          <span className="m-kit-chips">{chosen.map((one) => <span key={one.id} className="m-chip">{one.icon}{one.name}</span>)}</span>
        ) : (
          <span className={chosen[0] ? undefined : "m-dim"}>{chosen[0]?.name ?? words}</span>
        )}
        <I.Caret size={14} />
      </button>
      {open && (
        <Under label={words} onClose={() => setOpen(false)} over={Boolean(kit.channel)}>
          <Offers block={block} element={element} kind={kind} all={all} chosen={new Set(chosen.map((one) => one.id))} multi={multi} onTake={take} onClose={() => setOpen(false)} />
          {full && <p className="m-start-error" role="status">{t("kitTooManyChosen", { count: element.max_selected_items ?? 0 })}</p>}
        </Under>
      )}
    </span>
  );
}

function Offers(props: { block: string; element: Element; kind: string; all: Item[]; chosen: Set<string>; multi: boolean; onTake: (item: Item) => void; onClose: () => void }) {
  const kit = useKit();
  const { t } = kit;
  const { element, kind } = props;
  const [words, setWords] = useState("");
  const [marked, setMarked] = useState(0);
  const [offered, setOffered] = useState<{ parts: Part[]; why?: string } | null>(null);
  const list = useRef<HTMLDivElement>(null);
  const partsOf = (options: Option[], groups: Group[]): Part[] => [...(options.length ? [{ items: options.map(itemOf) }] : []),
    ...groups.map((group) => ({ label: plain(group.label), items: (group.options ?? []).map(itemOf) }))];
  const least = element.min_query_length ?? 3;
  const asks = kind === "external_select";
  useEffect(() => {
    if (!asks) return;
    if (words.trim().length < least) return setOffered({ parts: [] });
    let alive = true;
    const later = setTimeout(() => {
      void kit.load(props.block, element.action_id ?? "", words.trim()).then((answer) => alive && setOffered({ parts: partsOf(answer.options, answer.groups), why: answer.why }));
    }, 300);
    return () => {
      alive = false;
      clearTimeout(later);
    };
  }, [words]);
  const wanted = words.trim().toLowerCase();
  const shown: Part[] = asks
    ? (offered?.parts ?? [])
    : (kind === "static_select" ? partsOf(element.options ?? [], element.option_groups ?? []) : [{ items: props.all }])
        .map((part) => ({ ...part, items: part.items.filter((one) => calledBy(one, wanted)).slice(0, 100) }))
        .filter((part) => part.items.length > 0);
  const flat = shown.flatMap((part) => part.items);
  const at = Math.min(marked, Math.max(flat.length - 1, 0));
  useEffect(() => {
    list.current?.querySelector('[data-at="1"]')?.scrollIntoView({ block: "nearest" });
  }, [at]);
  let n = -1;
  return (
    <div className="m-kit-offers">
      <input
        autoFocus
        value={words}
        role="combobox"
        aria-expanded={flat.length > 0}
        aria-label={t("kitSearch")}
        placeholder={t("kitSearch")}
        onChange={(event) => (setWords(event.target.value), setMarked(0))}
        onKeyDown={(event) => {
          if (event.nativeEvent.isComposing) return;
          if (event.key === "Enter" && flat[at]) {
            event.preventDefault();
            props.onTake(flat[at]);
          } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
            event.preventDefault();
            if (flat.length) setMarked((at + (event.key === "ArrowDown" ? 1 : -1) + flat.length) % flat.length);
          } else if (event.key === "Escape") {
            event.stopPropagation();
            props.onClose();
          }
        }}
      />
      <div ref={list} role="listbox" aria-multiselectable={props.multi || undefined} className="m-kit-offer-list">
        {shown.map((part, index) => (
          <div key={index} role="group" aria-label={part.label}>
            {part.label && <div className="m-kit-group">{part.label}</div>}
            {part.items.map((one) => {
              n += 1;
              const here = n;
              return (
                <button key={`${one.id}-${here}`} type="button" role="option" data-at={here === at ? 1 : undefined} aria-selected={props.chosen.has(one.id)} className={here === at ? "m-marked" : undefined}
                  onMouseMove={() => setMarked(here)} onClick={() => props.onTake(one)}>
                  <span className="m-kit-tick">{props.chosen.has(one.id) && <I.Check size={14} />}</span>
                  {one.icon}
                  <span>{one.name}{one.note && <small>{one.note}</small>}</span>
                </button>
              );
            })}
          </div>
        ))}
        {flat.length === 0 && (
          <p className="m-dim m-kit-none" role="status">
            {offered?.why ? whyWords(t, offered.why) : asks && words.trim().length < least ? t("kitKeepTyping", { count: least }) : asks && !offered ? t("kitLoading") : t("kitNone")}
          </p>
        )}
      </div>
    </div>
  );
}

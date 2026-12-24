// Where people are picked to share with: each one picked is a chip in the
// field, and under it the server's people and groups that match what is
// typed — or, once it is pressed and before anything is typed, those the
// person may mean. An address is taken as it is written, too.
import { useEffect, useMemo, useRef, useState } from "react";
import { takesValues, typedValues, valuesSoFar } from "@leafen/shared-web/typedValues";
import { api, type Group, type Person } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { Face, Field, useEscape } from "./parts";

/**
 * Someone picked: a person by their account, which the drive suggested, a
 * group by its ID, or an address as it was written — which may be no
 * account's, or one that only says it is: `known` is for the first two.
 */
export type Chip = {
  key: string; name: string; address?: string; userId?: string; groupId?: string; known: boolean;
  /** Looked for and no account has the address: such a chip is marked. */ none?: boolean;
};

const ofPerson = ({ emailAddress, displayName, permissionId }: Person): Chip => ({
  key: emailAddress.toLowerCase() || permissionId, name: displayName || emailAddress, address: emailAddress, userId: permissionId, known: true,
});
const ofGroup = (group: Group): Chip => ({ key: `group:${group.groupId}`, name: group.displayName, groupId: group.groupId, known: true });

/** Whom a chip names to the drive: someone suggested by their account's ID, whatever is known of their address. */
export const keyOf = (chip: Chip): string => chip.userId ?? chip.address ?? "";

/** An address as a chip, when the text is one. */
export function chipOf(text: string): Chip | null {
  const [address = "", ...more] = typedValues(text.toLowerCase(), "spaces", "semicolons");
  return !more.length && /^[^\s@]+@[^\s@]+$/u.test(address) ? { key: address, name: address, address, known: false } : null;
}

/**
 * A chip as whom it is here: an address written out before the drive had suggested anyone by it is the person the
 * drive finds by exactly that address, their account known though nobody has proven the address theirs.
 */
export async function settled(chip: Chip): Promise<Chip> {
  if (chip.known || !chip.address) return chip;
  const { people } = await api.people(chip.address);
  const person = people.find((each) => each.emailAddress.toLowerCase() === chip.address);
  return person ? ofPerson(person) : chip;
}

export function PeopleField({ label, chips, onChips, focus = true, groups = true, self = false, typed = false, most = Infinity, className }: {
  label: string; chips: Chip[]; onChips: (chips: Chip[]) => void; focus?: boolean; /** Whether groups may be picked too. */ groups?: boolean;
  /** Whether the person may pick themselves, found as anyone by their name or address. */ self?: boolean;
  /** Whether it waits for something to be typed before it offers anyone, as for an approval. */ typed?: boolean;
  /** How many it takes: full, it offers no one more and is typed in again once someone is taken out. */ most?: number; className?: string;
}) {
  const { about } = useDrive();
  const [text, setText] = useState("");
  const [open, setOpen] = useState(false);
  const [found, setFound] = useState<{ text: string; people: Person[]; groups: Group[] }>({ text: "", people: [], groups: [] });
  const [at, setAt] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => void (focus && input.current?.focus()), [focus]);
  const asked = text.trim();
  useEffect(() => {
    if (!open) return setFound({ text: asked, people: [], groups: [] });
    let live = true;
    const wait = window.setTimeout(() => {
      api.people(asked).then((answer) => live && (setFound({ text: asked, people: answer.people, groups: answer.groups ?? [] }), setAt(0)), () => undefined);
    }, asked ? 120 : 0);
    return () => {
      live = false;
      window.clearTimeout(wait);
    };
  }, [asked, open]);
  const now = useRef({ chips, onChips });
  useEffect(() => void (now.current = { chips, onChips }));
  const looked = useRef(new Set<string>());
  useEffect(() => {
    for (const chip of chips) {
      if (chip.known || looked.current.has(chip.key)) continue;
      looked.current.add(chip.key);
      settled(chip).then((sure) => {
        const held = now.current;
        const found = sure.known ? sure : { ...chip, none: true };
        if (held.chips.some((each) => each.key === chip.key && !each.known)) held.onChips(held.chips.map((each) => (each.key === chip.key ? found : each)));
      }, () => looked.current.delete(chip.key));
    }
  }, [chips]);
  const offered = useMemo(() => {
    const picked = new Set(chips.map((chip) => chip.key));
    const me = about.user;
    const named = asked.toLowerCase();
    const mine = self && named && [me.displayName, me.emailAddress].some((each) => each.toLowerCase().startsWith(named)) ? [{ ...me, permissionId: me.permissionId ?? "" }] : [];
    const people = [...mine, ...found.people.filter((person) => person.permissionId !== me.permissionId)].map((person) => ({ chip: ofPerson(person), under: person.emailAddress }));
    const gathered = groups ? found.groups.map((group) => ({ chip: ofGroup(group), under: t("share.groupOf", { count: group.memberCount ?? 0 }) })) : [];
    // An address nobody here has is offered as it is written.
    const written = chipOf(asked);
    const own = written && found.text === asked && !people.length && !gathered.length ? [{ chip: written, under: written.name }] : [];
    return [...people, ...gathered, ...own].filter(({ chip }) => !picked.has(chip.key));
  }, [found, chips, about.user, asked, self, groups]);
  const full = chips.length >= most;
  const showing = open && !full && offered.length > 0 && (asked !== "" || !typed);
  // What is left of the first address typed so far, shown on after it.
  const first = offered[at]?.chip.address ?? "";
  const rest = showing && asked && found.text === asked && first.toLowerCase().startsWith(text.toLowerCase()) ? first.slice(text.length) : "";
  const addAll = (more: Chip[], left = "") => {
    const fresh = more.filter((chip, index) => !chips.some((each) => each.key === chip.key) && more.findIndex((each) => each.key === chip.key) === index);
    if (fresh.length) onChips([...chips, ...fresh]);
    setText(left);
    setAt(0);
    // Who else is offered waits for a press or more typed.
    setOpen(left !== "");
    input.current?.focus();
  };
  const add = (chip: Chip | null) => {
    if (!chip) return false;
    addAll([chip]);
    return true;
  };
  // Addresses a comma, a semicolon or a space ends become chips; a name being looked for keeps them.
  const type = (typed: string) => {
    const { ended, typing } = valuesSoFar(typed, "spaces", "semicolons");
    const made = ended.map(chipOf).filter((chip) => chip !== null);
    if (made.length && made.length === ended.length) return addAll(made, typing);
    setText(typed);
    setOpen(true);
  };
  useEffect(() => {
    if (!open) return;
    const away = (event: MouseEvent) => event.target instanceof Node && !box.current?.contains(event.target) && setOpen(false);
    window.addEventListener("mousedown", away);
    return () => window.removeEventListener("mousedown", away);
  }, [open]);
  return (
    <div className={`people-field ${className ?? ""}`} ref={box}>
      <Field label={label} filled={chips.length > 0 || Boolean(text)} className="with-chips"
        onClick={(event) => {
          input.current?.focus();
          if (!(event.target as Element).closest(".share-chip")) setOpen(true);
        }}
      >
        {chips.map((chip) => (
          <span key={chip.key} className="share-chip">
            {chip.none ? (
              <span className="share-chip-alert" data-tip={t("share.noAccount")} aria-label={t("share.noAccount")}>
                <Icon name="info" size={18} />
              </span>
            ) : (
              <Face name={chip.name} group={Boolean(chip.groupId)} unknown={!chip.known} small />
            )}
            <span className="share-chip-name">{chip.name}</span>
            <button type="button" aria-label={t("share.takeOut", { name: chip.name })} onClick={() => onChips(chips.filter((each) => each !== chip))}>
              <Icon name="close" size={16} />
            </button>
          </span>
        ))}
        <span className="people-typing">
          <input
            ref={input} aria-label={label} role="combobox" aria-expanded={showing} aria-autocomplete="list" autoComplete="off" spellCheck={false} readOnly={full} value={text}
            {...takesValues(type, (words) => (setText(words), setOpen(true)))}
            onPaste={(event) => {
              const many = typedValues(event.clipboardData.getData("text"), "spaces", "semicolons").map(chipOf).filter((chip) => chip !== null);
              if (many.length < 2) return;
              event.preventDefault();
              addAll(many, text);
            }}
            onKeyDown={(event) => {
              if (event.nativeEvent.isComposing) return;
              if (showing && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
                event.preventDefault();
                setAt((at + (event.key === "ArrowDown" ? 1 : -1) + offered.length) % offered.length);
              } else if ((event.key === "Enter" || (event.key === "Tab" && text)) && showing && found.text === asked) {
                event.preventDefault();
                add(offered[at].chip);
              } else if (event.key === "Enter" && add(chipOf(text))) event.preventDefault();
              else if (event.key === "Backspace" && !text && chips.length) onChips(chips.slice(0, -1));
            }}
            onBlur={() => chipOf(text) && !showing && add(chipOf(text))}
          />
          {rest && (
            <span className="people-rest" aria-hidden>
              <span>{text}</span>
              {rest}
            </span>
          )}
        </span>
      </Field>
      {showing && <Offers offered={offered} at={at} onAt={setAt} onPick={add} onClose={() => setOpen(false)} />}
    </div>
  );
}

function Offers({ offered, at, onAt, onPick, onClose }: {
  offered: { chip: Chip; under: string }[]; at: number; onAt: (at: number) => void; onPick: (chip: Chip) => void; onClose: () => void;
}) {
  useEscape(onClose);
  return (
    <div className="people-offers" role="listbox">
      {offered.map(({ chip, under }, index) => (
        <button
          key={chip.key} type="button" role="option" aria-selected={index === at} className={`people-offer${index === at ? " at" : ""}`}
          onMouseEnter={() => onAt(index)} onMouseDown={(event) => event.preventDefault()} onClick={() => onPick(chip)}
        >
          <Face name={chip.name} group={Boolean(chip.groupId)} />
          <span className="people-names">
            <span>{chip.name}</span>
            <span>{under}</span>
          </span>
        </button>
      ))}
    </div>
  );
}

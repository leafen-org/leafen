// The setup cards above Home and My Drive, as the original's: each with its
// action and a way to close it, the group shown in full or in short, and
// "remind me later" to put it away for now.
import { useServiceAnswers } from "@leafen/shared-web/serverServices";
import { useEffect, useState } from "react";
import { t, type MessageKey } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { Menu } from "../Menu";
import { go } from "../router";
import { leaveFor, openPlace } from "../shell/openPlace";
import { useDrive } from "../state";

type Card = { id: string; title: MessageKey; body: MessageKey; action: MessageKey; icon: "share" | "sharedDrive" | "word" | "move"; run: () => void };

const KEY = "leafen:drive:setup";
/** Told when the setup's state changes, so the cards and the help menu's line agree. */
const CHANGED = "leafen:drive:setup";

/** What was done with the setup: cards closed, put away until a time, hidden from the help menu. */
type SetupState = { closed: string[]; later: number; hidden: boolean };

function read(): SetupState {
  try {
    return { closed: [], later: 0, hidden: false, ...(JSON.parse(localStorage.getItem(KEY) ?? "{}") as object) };
  } catch {
    return { closed: [], later: 0, hidden: false };
  }
}

function save(next: SetupState): void {
  localStorage.setItem(KEY, JSON.stringify(next));
  window.dispatchEvent(new Event(CHANGED));
}

/** The setup's state, kept up as it changes anywhere. */
function useSetupState(): SetupState {
  const [state, setState] = useState(read);
  useEffect(() => {
    const changed = () => setState(read());
    window.addEventListener(CHANGED, changed);
    return () => window.removeEventListener(CHANGED, changed);
  }, []);
  return state;
}

/** The help menu's first line, as the original's: how far the setup is, and hiding or showing its guide; null once every card is closed. */
export function useSetupLine(): { percent: number; hidden: boolean; toggle: () => void } | null {
  const { about } = useDrive();
  const state = useSetupState();
  const office = useServiceAnswers("office");
  const who = { drives: about.canCreateDrives !== false, administrator: about.leafenOrganization?.administrator === true, office };
  const left = cardIds(who).filter((id) => !state.closed.includes(id)).length;
  if (!left) return null;
  const hidden = state.hidden || state.later > Date.now();
  return { percent: percentOf(left, who), hidden, toggle: () => save({ ...state, hidden: !hidden, later: 0 }) };
}

type Who = { drives: boolean; administrator: boolean; office?: boolean };
const cardIds = ({ drives, administrator, office = true }: Who) => [...(administrator ? ["import"] : []), "share", ...(drives ? ["shared-drive"] : []), ...(office ? ["office"] : [])];
/** How far the setup is, as the original counts it: a tenth before any card is done, the rest shared by the cards. */
const percentOf = (left: number, who: Who) => {
  const all = cardIds(who).length;
  return Math.round(10 + (90 * (all - left)) / all);
};

export function SetupCards() {
  const { about } = useDrive();
  const state = useSetupState();
  const [short, setShort] = useState(false);
  const [menu, setMenu] = useState<{ end: number; y: number; id: string } | null>(null);
  const office = useServiceAnswers("office");
  const who = { drives: about.canCreateDrives !== false, administrator: about.leafenOrganization?.administrator === true, office };
  const all: Card[] = [
    // An administrator is told first of bringing the organization's files in from another drive: the admin console's data migration, in a tab of its own.
    ...(who.administrator ? [{ id: "import", title: "setup.import.title", body: "setup.import.body", action: "setup.import.action", icon: "move", run: () => openPlace("/drive/ac/data/migration") } as const] : []),
    { id: "share", title: "setup.share.title", body: "setup.share.body", action: "setup.share.action", icon: "share", run: () => document.getElementById("drive-file-input")?.click() },
    // One who may not make shared drives, as a guest, isn't told to.
    ...(about.canCreateDrives === false ? [] : [{ id: "shared-drive", title: "setup.sharedDrive.title", body: "setup.sharedDrive.body", action: "setup.sharedDrive.action", icon: "sharedDrive", run: () => go("/drive/shared-drives") } as const]),
    // The office's card while the server has the office on (shared-web serverServices.ts).
    ...(office ? [{ id: "office", title: "setup.office.title", body: "setup.office.body", action: "setup.office.action", icon: "word", run: () => leaveFor("/office/document") } as const] : []),
  ];
  const cards = all.filter((card) => !state.closed.includes(card.id));
  if (!cards.length || state.hidden || state.later > Date.now()) return null;
  const percent = percentOf(cards.length, who);
  // Short, two stay and the rest are counted.
  const shown = short ? cards.slice(0, 2) : cards;
  return (
    <section className="setup">
      <div className="setup-head">
        <span className="setup-progress" style={{ ["--done" as string]: `${percent}%` }} aria-hidden />
        <span className="grow">{t("setup.title", { percent })}</span>
        <button className="text-button" onClick={() => save({ ...state, later: Date.now() + 7 * 86400000 })}>
          {t("setup.remind")}
        </button>
      </div>
      {shown.map((card) => (
        <div key={card.id} className="setup-card">
          <span className={`setup-icon setup-${card.id}`}>{card.icon === "word" ? <KindIcon kind="word" size={24} /> : <Icon name={card.icon} size={24} />}</span>
          <div className="grow">
            <div className="setup-title">{t(card.title)}</div>
            <div className="muted">{t(card.body)}</div>
          </div>
          {/* Taking a card's step is doing it: the card goes, and the setup is further on. */}
          <button className="text-button primary" onClick={() => (card.run(), save({ ...state, closed: [...state.closed, card.id] }))}>
            {t(card.action)}
          </button>
          <button
            className="icon-button"
            aria-label={t("setup.more")}
            aria-haspopup="menu"
            aria-expanded={menu?.id === card.id}
            onClick={(event) => {
              const box = event.currentTarget.getBoundingClientRect();
              setMenu({ end: box.right, y: box.bottom, id: card.id });
            }}
          >
            <Icon name="more" size={24} />
          </button>
        </div>
      ))}
      {cards.length > 2 && (
        <div className="setup-foot">
          <button className="setup-toggle" onClick={() => setShort(!short)}>
            <Icon name={short ? "down" : "up"} size={18} /> {short ? t("setup.expand", { count: cards.length - 2 }) : t("setup.collapse")}
          </button>
        </div>
      )}
      {menu && (
        <Menu
          items={[{ label: t("setup.dismiss"), onSelect: () => save({ ...state, closed: [...state.closed, menu.id] }) }]}
          end={menu.end} y={menu.y} onClose={() => setMenu(null)} label={t("setup.more")} className="setup-menu"
        />
      )}
    </section>
  );
}

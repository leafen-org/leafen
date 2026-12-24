// The conversation header's star and its ⋮ menu. The star ("Move channel" while
// not starred, "Currently in Starred" once it is, filled; in one of the
// reader's own sections, that section's mark and "Currently in: …") opens "Move
// to…" with Starred and the sections to tick or untick, making one and taking
// it out of where it is; the ⋮ menu has the channel's details, copying its name
// or link, starring it, moving it, its settings, opening it in the split view
// and leaving it — in the split view's narrow header, how the reader hears of
// it and searching it first. An archived channel's has no starring or moving
// (its header's star has).
import { useState, type ReactNode } from "react";

import { EmojiFace } from "./EmojiFace";
import type { Conversation } from "./Frame";
import * as I from "./icons";
import { IconButton } from "./ui";
import type { Words } from "./words";
import { MenuParts } from "./MenuParts";
import { Submenu, SubmenuRow } from "./Submenu";
import { NotifyLines, NotifyMore } from "./NotifyMenu";

/** The reader's own sections a conversation can move to, which one holds it,
 * and making one (the first, or another). */
export type MovePlaces = {
  places: { id: string; name: string; emoji: string; here: boolean }[];
  onMove: (section: string | null) => void;
  onNewSection: () => void;
};

// "Move to…": the sidebar's sections a conversation can go to — Starred and
// the reader's own (ticked one again: back to its built-in section) — and
// making one ("첫 섹션 만들기" before there is any, "새 섹션 생성" after); once
// there are some, a conversation's (removable) adds taking it out of the one
// it is in, Starred too. A sidebar row's own menu adds editing them all.
export function MoveLines({ t, starred, onStar, onDone, move, newWord, removable, onEditAll, starredWord }: {
  t: Words; starred: boolean; onStar: (add: boolean) => void; onDone: () => void; move?: MovePlaces; newWord?: string;
  // A conversation's: "… 에서 제거" for the section or Starred it is in.
  removable?: boolean;
  // Managing every section at once, the sidebar's bulk management.
  onEditAll?: () => void;
  // What Starred is called where it stands (the Files tab's: "Starred").
  starredWord?: string;
}) {
  const here = move?.places.find((place) => place.here);
  const some = Boolean(move && move.places.length > 0);
  const press = (run: () => void) => () => {
    onDone();
    run();
  };
  return (
    <>
      <div className="m-menu-group">{t("moveTo")}</div>
      <button type="button" role="menuitemradio" aria-checked={starred} onClick={press(() => onStar(!starred))}>
        {starred && <span className="m-menu-check"><I.Check size={16} /></span>}
        <span className="m-move-mark"><I.Star size={15} filled={starred} /></span>
        <span className="m-move-name">{starredWord ?? t("starredSection")}</span>
      </button>
      {move?.places.map((place) => (
        <button key={place.id} type="button" role="menuitemradio" aria-checked={place.here} onClick={press(() => move.onMove(place.here ? null : place.id))}>
          {place.here && <span className="m-menu-check"><I.Check size={16} /></span>}
          <span className="m-move-mark">{place.emoji ? <EmojiFace name={place.emoji} /> : <I.BulletList size={15} />}</span>
          <span className="m-move-name">{place.name}</span>
        </button>
      ))}
      {move && (
        <>
          <div className="m-menu-line" role="separator" />
          <button type="button" role="menuitem" onClick={press(move.onNewSection)}>
            <span className="m-move-mark"><I.Plus size={16} /></span>
            <span className="m-move-name">{newWord ?? (some ? t("sectionCreateNew") : t("sectionFirst"))}</span>
          </button>
          {removable && some && (here || starred) && (
            <button type="button" role="menuitem" onClick={press(() => (here ? move.onMove(null) : onStar(false)))}>
              <span className="m-move-name">{t("sectionRemoveFrom", { section: here ? here.name : (starredWord ?? t("starredSection")) })}</span>
            </button>
          )}
          {onEditAll && <div className="m-menu-line" role="separator" />}
          {onEditAll && <button type="button" role="menuitem" onClick={press(onEditAll)}><span className="m-move-name">{t("sectionEditAll")}</span></button>}
        </>
      )}
    </>
  );
}

function MoveMenu(props: { t: Words; starred: boolean; onStar: (add: boolean) => void; onDone: () => void; move?: MovePlaces; newWord?: string; starredWord?: string; removable?: boolean }) {
  return (
    <div className="m-menu m-move-menu" role="menu">
      <MoveLines {...props} />
    </div>
  );
}

/** The star and its sections' menu: an icon in a conversation's header, a
 * bordered "☆ ▾" (pill) in its details window — an archived channel's
 * bare "☆". */
export function StarButton({ t, starred, onStar, move, pill, bare, dm, named, newWord, starredWord }: {
  t: Words; starred: boolean; onStar: (add: boolean) => void; move?: MovePlaces; pill?: boolean; bare?: boolean;
  // A direct message's or a group's: "대화 이동".
  dm?: boolean;
  // What it says over something not a conversation (a file: "파일 이동"), and what Starred and making a section are called there.
  named?: string;
  newWord?: string;
  starredWord?: string;
}) {
  const [open, setOpen] = useState(false);
  // A conversation in one of the reader's sections shows that section's mark.
  const here = named ? undefined : move?.places.find((place) => place.here);
  // The details window's names adding it to Starred; the header's moving it.
  const unstarred = pill ? (dm ? "dmAddToStarred" : "addToStarred") : dm ? "dmMove" : "starChannel";
  const label = named ?? (here ? t("currentlyIn", { section: here.name }) : starred ? t("starredNow") : t(unstarred));
  const mark = (size: number) => (here ? (here.emoji ? <EmojiFace name={here.emoji} /> : <I.BulletList size={size} />)
    : <span className={starred ? "m-starred" : "m-unstarred"}><I.Star size={size} filled={starred} /></span>);
  return (
    <div className="m-menu-holder">
      {pill ? (
        <button type="button" className="m-details-pill" aria-label={label} title={label} aria-expanded={open} onClick={() => setOpen(!open)}>
          {mark(14)}
          {!bare && <I.Caret size={10} />}
        </button>
      ) : (
        <IconButton label={label} onClick={() => setOpen(!open)}>
          {mark(18)}
        </IconButton>
      )}
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setOpen(false)} />
          <MoveMenu t={t} starred={starred} onStar={onStar} onDone={() => setOpen(false)} move={move} newWord={newWord} starredWord={starredWord} removable={!named} />
        </>
      )}
    </div>
  );
}

/** Another mark that opens the same menu: a code channel's box. */
export function MoveButton({ t, className, starred, onStar, move, children }: {
  t: Words; className: string; starred: boolean; onStar: (add: boolean) => void; move?: MovePlaces; children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const label = t("starChannel");
  return (
    <span className="m-menu-holder">
      <button type="button" className={className} aria-label={label} title={label} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>{children}</button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setOpen(false)} />
          <MoveMenu t={t} starred={starred} onStar={onStar} onDone={() => setOpen(false)} move={move} removable />
        </>
      )}
    </span>
  );
}

export function ChannelMenu(props: {
  t: Words;
  starred: boolean;
  onStar: (add: boolean) => void;
  onDetails: () => void;
  onSettings?: () => void;
  // A channel's "채널에 템플릿 추가", before its settings.
  onTemplate?: () => void;
  onWorkflow?: () => void;
  onCopyName: () => void;
  onCopyLink: () => void;
  // Where its header has no button for one: a call begun, and its link copied.
  onCall?: { begin: () => void; copy: () => void };
  onLeave?: () => void;
  archived?: boolean;
  // Seen from outside: nothing of the reader's own list.
  outside?: boolean;
  // A direct message's: its words say 대화, its person's full profile
  // opens, and the person is hidden (a red "숨기기", last).
  dm?: boolean;
  onProfile?: () => void;
  vip?: { on: boolean; set: (on: boolean) => void };
  onHide?: () => void;
  move?: MovePlaces;
  notify?: { of: Conversation; chosen: string; onSet: Parameters<typeof NotifyLines>[0]["onSet"] };
  onSearch?: () => void;
  // A header without its own search button (the split view's, a code channel's): searching first, not under its details.
  narrow?: boolean;
  onSplit?: () => void;
}) {
  const { t } = props;
  const [open, setOpen] = useState(false);
  const [sub, setSub] = useState<"" | "details" | "copy" | "move" | "more">("");
  const done = () => {
    setOpen(false);
    setSub("");
  };
  const item = (word: string, run: () => void, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger-item" : undefined} onClick={() => { done(); run(); }}>
      <span>{word}</span>
    </button>
  );
  const holder = (key: "details" | "copy" | "move", word: string, inner: ReactNode) => (
    <SubmenuRow open={sub === key} onOpen={() => setSub(key)} onClose={() => setSub("")} row={<><span>{word}</span><I.CaretRight size={14} /></>}>
      {inner}
    </SubmenuRow>
  );
  return (
    <div className="m-menu-holder">
      <IconButton label={t(props.dm ? "conversationActions" : "channelActions")} onClick={() => setOpen(!open)}>
        <I.Kebab size={18} />
      </IconButton>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={done} />
          <div className="m-menu m-channel-menu" role="menu">
            <MenuParts t={t} menu="conversation" rows={{
              details: holder("details", t(props.dm ? "dmDetailsMenu" : "detailsMenu"),
                <Submenu>
                  {item(t(props.dm ? "dmOpenDetails" : "openDetails"), props.onDetails)}
                  {!props.narrow && props.onSearch && item(t(props.dm ? "searchInConversation" : "searchInChannel"), props.onSearch)}
                </Submenu>),
              copy: holder("copy", t("copyMenu"),
                <Submenu className="m-submenu-short">
                  {item(t("copyName"), props.onCopyName)}
                  {item(t("copyLink"), props.onCopyLink)}
                  {props.onCall && item(t("huddleCopyLink"), props.onCall.copy)}
                </Submenu>),
              split: props.onSplit && (
                <button type="button" role="menuitem" onClick={() => (done(), props.onSplit?.())}><I.SidePane size={16} /><span>{t("openInSplit")}</span></button>
              ),
              profile: props.onProfile && item(t("viewFullProfile"), props.onProfile),
              search: props.narrow && props.onSearch && item(t(props.dm ? "searchInConversation" : "searchInChannel"), props.onSearch),
              call: props.onCall && item(t("huddleStart"), props.onCall.begin),
              settings: props.onSettings && item(t("editSettings"), props.onSettings),
              template: props.onTemplate && item(t("ctAddToChannelMenu"), props.onTemplate),
              workflow: props.onWorkflow && item(t("wfAddHere"), props.onWorkflow),
              star: !props.archived && !props.outside && item(t(props.dm ? (props.starred ? "dmRemoveFromStarred" : "dmAddToStarred") : props.starred ? "removeFromStarred" : "addToStarred"), () => props.onStar(!props.starred)),
              move: !props.archived && !props.outside && holder("move", t(props.dm ? "dmMove" : "starChannel"),
                <div className="m-submenu-left-holder"><MoveMenu t={t} starred={props.starred} onStar={props.onStar} onDone={done} move={props.move} removable /></div>),
              vip: props.vip && item(t(props.vip.on ? "vipRemove" : "vipAdd"), () => props.vip?.set(!props.vip.on)),
              notify: props.notify && <NotifyLines t={t} chosen={props.notify.chosen} onSet={props.notify.onSet} close={done} plain />,
              "notify-more": props.notify && (
                <NotifyMore t={t} of={props.notify.of} open={sub === "more"} onOpen={() => setSub("more")} onClose={() => setSub("")} onSet={props.notify.onSet} close={done} />
              ),
              hide: props.onHide && item(t("hidePerson"), props.onHide, true),
              leave: props.onLeave && item(t("leaveChannel"), props.onLeave, true),
            }} />
          </div>
        </>
      )}
    </div>
  );
}

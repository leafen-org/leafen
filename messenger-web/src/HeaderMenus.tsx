// The conversation header's star and its ⋮ menu, as Slack's. The star
// ("Move channel" while not starred, "Currently in Starred" once it is,
// filled) opens "Move to…" with Starred to tick or untick; the ⋮ menu has
// the channel's details, copying its name or link, starring it, moving it,
// its settings, opening it in the split view and leaving it — in the split
// view's narrow header, how the reader hears of it and searching it first.
// Its summaries, templates and workflows are Slack's AI and its apps', left out here.
import { useState, type ReactNode } from "react";

import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { IconButton } from "./ui";
import type { Words } from "./words";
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
// making one ("첫 섹션 만들기" before there is any). A sidebar row's own menu
// words making one its way and adds taking it out of the section it is in.
export function MoveLines({ t, starred, onStar, onDone, move, newWord, removeFrom, onEditAll, starredWord }: {
  t: Words; starred: boolean; onStar: (add: boolean) => void; onDone: () => void; move?: MovePlaces; newWord?: string; removeFrom?: () => void;
  // Managing every section at once, the sidebar's bulk management.
  onEditAll?: () => void;
  // What Starred is called where it stands (the Files tab's: "Starred").
  starredWord?: string;
}) {
  const here = move?.places.find((place) => place.here);
  return (
    <>
      <div className="m-menu-group">{t("moveTo")}</div>
      <button
        type="button"
        role="menuitemradio"
        aria-checked={starred}
        onClick={() => {
          onDone();
          onStar(!starred);
        }}
      >
        <span className="m-menu-check">{starred && <I.Check size={14} />}</span>
        <I.Star size={14} filled />
        <span>{starredWord ?? t("starredSection")}</span>
      </button>
      {move?.places.map((place) => (
        <button
          key={place.id}
          type="button"
          role="menuitemradio"
          aria-checked={place.here}
          onClick={() => {
            onDone();
            move.onMove(place.here ? null : place.id);
          }}
        >
          <span className="m-menu-check">{place.here && <I.Check size={14} />}</span>
          {place.emoji ? <span><EmojiFace name={place.emoji} /></span> : <I.BulletList size={14} />}
          <span>{place.name}</span>
        </button>
      ))}
      {move && (
        <>
          <div className="m-menu-line" role="separator" />
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              onDone();
              move.onNewSection();
            }}
          >
            <span className="m-menu-check" />
            <span>{newWord ?? (move.places.length > 0 ? t("sectionNew") : t("sectionFirst"))}</span>
          </button>
          {here && removeFrom && (
            <button type="button" role="menuitem" onClick={() => (onDone(), removeFrom())}>
              <span className="m-menu-check" />
              <span>{t("sectionRemoveFrom", { section: here.name })}</span>
            </button>
          )}
          {onEditAll && <div className="m-menu-line" role="separator" />}
          {onEditAll && <button type="button" role="menuitem" onClick={() => (onDone(), onEditAll())}><span className="m-menu-check" /><span>{t("sectionEditAll")}</span></button>}
        </>
      )}
    </>
  );
}

function MoveMenu(props: { t: Words; starred: boolean; onStar: (add: boolean) => void; onDone: () => void; move?: MovePlaces; newWord?: string; starredWord?: string }) {
  return (
    <div className="m-menu m-move-menu" role="menu">
      <MoveLines {...props} />
    </div>
  );
}

/** The star and its sections' menu: an icon in a conversation's header, a
 * bordered "☆ ▾" (pill) in its details window. */
export function StarButton({ t, starred, onStar, move, pill, named, newWord, starredWord }: {
  t: Words; starred: boolean; onStar: (add: boolean) => void; move?: MovePlaces; pill?: boolean;
  // What it says over something not a conversation (a file: "파일 이동"), and what Starred and making a section are called there.
  named?: string;
  newWord?: string;
  starredWord?: string;
}) {
  const [open, setOpen] = useState(false);
  const label = named ?? (starred ? t("starredNow") : t("starChannel"));
  return (
    <div className="m-menu-holder">
      {pill ? (
        <button type="button" className="m-details-pill" aria-label={label} title={label} aria-expanded={open} onClick={() => setOpen(!open)}>
          <span className={starred ? "m-starred" : undefined}><I.Star size={14} filled={starred} /></span>
          <I.Caret size={10} />
        </button>
      ) : (
        <IconButton label={label} onClick={() => setOpen(!open)}>
          <span className={starred ? "m-starred" : undefined}>
            <I.Star size={18} filled={starred} />
          </span>
        </IconButton>
      )}
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setOpen(false)} />
          <MoveMenu t={t} starred={starred} onStar={onStar} onDone={() => setOpen(false)} move={move} newWord={newWord} starredWord={starredWord} />
        </>
      )}
    </div>
  );
}

export function ChannelMenu(props: {
  t: Words;
  starred: boolean;
  onStar: (add: boolean) => void;
  onDetails: () => void;
  onSettings?: () => void;
  // A channel's "채널에 템플릿 추가", in Slack's place before its settings.
  onTemplate?: () => void;
  onWorkflow?: () => void;
  onCopyName: () => void;
  onCopyLink: () => void;
  onLeave?: () => void;
  // A direct message's: its words say 대화, its person's full profile
  // opens, and the person is hidden (Slack's red "숨기기", last).
  dm?: boolean;
  onProfile?: () => void;
  vip?: { on: boolean; set: (on: boolean) => void };
  onHide?: () => void;
  move?: MovePlaces;
  notify?: { chosen: string; onSet: Parameters<typeof NotifyLines>[0]["onSet"] };
  onSearch?: () => void;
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
  const splitLine = props.onSplit && (
    <button type="button" role="menuitem" onClick={() => (done(), props.onSplit?.())}><I.SidePane size={16} /><span>{t("openInSplit")}</span></button>
  );
  const holder = (key: "details" | "copy" | "move", word: string, inner: ReactNode) => (
    <SubmenuRow open={sub === key} onOpen={() => setSub(key)} onClose={() => setSub("")} row={<><span>{word}</span><I.CaretRight size={14} /></>}>
      {inner}
    </SubmenuRow>
  );
  return (
    <div className="m-menu-holder">
      <IconButton label={t("channelActions")} onClick={() => setOpen(!open)}>
        <I.Kebab size={18} />
      </IconButton>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={done} />
          <div className="m-menu m-channel-menu" role="menu">
            {props.notify && (
              <>
                <NotifyLines t={t} chosen={props.notify.chosen} onSet={props.notify.onSet} close={done} plain />
                <NotifyMore t={t} open={sub === "more"} onOpen={() => setSub("more")} onClose={() => setSub("")} onSet={props.notify.onSet} close={done} className="m-submenu-left" />
                <div className="m-menu-line" role="separator" />
              </>
            )}
            {props.onSearch && <>{item(t(props.dm ? "searchInConversation" : "searchInChannel"), props.onSearch)}<div className="m-menu-line" role="separator" /></>}
            {holder("details", t(props.dm ? "dmDetailsMenu" : "detailsMenu"),
              <Submenu className="m-submenu-left">{item(t(props.dm ? "dmOpenDetails" : "openDetails"), props.onDetails)}</Submenu>)}
            {props.onProfile && item(t("viewFullProfile"), props.onProfile)}
            {holder(
              "copy",
              t("copyMenu"),
              <Submenu className="m-submenu-left">
                {item(t("copyName"), props.onCopyName)}
                {item(t("copyLink"), props.onCopyLink)}
              </Submenu>,
            )}
            {item(t(props.dm ? (props.starred ? "dmRemoveFromStarred" : "dmAddToStarred") : props.starred ? "removeFromStarred" : "addToStarred"), () => props.onStar(!props.starred))}
            {holder("move", t(props.dm ? "dmMove" : "starChannel"), <div className="m-submenu-left-holder"><MoveMenu t={t} starred={props.starred} onStar={props.onStar} onDone={done} move={props.move} /></div>)}
            {(props.onTemplate || props.onSettings) && <div className="m-menu-line" role="separator" />}
            {props.onTemplate && item(t("ctAddToChannelMenu"), props.onTemplate)}
            {props.onWorkflow && item(t("wfAddHere"), props.onWorkflow)}
            {props.onSettings && item(t("editSettings"), props.onSettings)}
            {props.onSplit && !props.vip && <div className="m-menu-line" role="separator" />}
            {props.onSplit && !props.vip && splitLine}
            {props.onLeave && (
              <>
                <div className="m-menu-line" role="separator" />
                {item(t("leaveChannel"), props.onLeave, true)}
              </>
            )}
            {props.vip && (
              <>
                <div className="m-menu-line" role="separator" />
                {item(t(props.vip.on ? "vipRemove" : "vipAdd"), () => props.vip?.set(!props.vip.on))}
                {props.onSplit && splitLine}
              </>
            )}
            {props.onHide && (
              <>
                <div className="m-menu-line" role="separator" />
                {item(t("hidePerson"), props.onHide, true)}
              </>
            )}
          </div>
        </>
      )}
    </div>
  );
}

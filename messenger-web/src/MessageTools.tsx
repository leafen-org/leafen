// The tools that come over a message the pointer is on, as Slack's: quick
// reactions, more reactions, its thread, forwarding it, a to-do, and its menu (edit, save,
// a reminder, pin, delete).
import { copyText } from "@leafen/shared-web/copyText";
import { useContext, useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { Confirm, MessageCard } from "./Confirm";
import { CustomTime } from "./CustomTime";
import { EmojiPicker } from "./EmojiPicker";
import { emojiTitle, useEmojiNames } from "./emoji";
import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { runShortcut } from "./kit/useOffers";
import { when, type MessageActions, type ShownMessage } from "./Message";
import { plainLines } from "./mrkdwn";
import { narrow } from "./phone";
import { useQuick } from "./quick";
import { reminderChoices } from "./schedule";
import { useFoldedTools } from "./oneAtATime";
import { besideButton, Catch } from "./Under";
import type { Word, Words } from "./words";
import { Submenu, SubmenuRow } from "./Submenu";
import { AddToList } from "./AddToList";
import { CodeChannelNew } from "./CodeChannelNew";
import { broadcast } from "./liveBus";
import { useMyPref } from "./myPrefs";
import { mayDelete, useGuest } from "./guest";
import { PeopleContext } from "./usePeople";

export function Tools(props: {
  t: Words;
  language: string;
  message: ShownMessage;
  actions: MessageActions;
  onEdit: () => void;
  // What a key on the message asked of these tools, done then let go.
  asked?: "react" | "delete" | "unpin" | "remind" | "menu" | null;
  onAsked?: () => void;
}) {
  const { t, message, actions, onEdit } = props;
  const quick = useQuick();
  const [picking, setPicking] = useState(false);
  const [menu, setMenu] = useState(false);
  const [reminding, setReminding] = useState(false);
  const [customReminder, setCustomReminder] = useState(false);
  const [organizing, setOrganizing] = useState(false);
  const [connecting, setConnecting] = useState(false);
  const [listing, setListing] = useState(false);
  const [coding, setCoding] = useState(false);
  const todo = actions.todoAt?.(message.ts);
  // In the simplified layout the tools over a message are its menu's first.
  const folded = useFoldedTools();
  const [confirming, setConfirming] = useState(false);
  const [unpinning, setUnpinning] = useState(false);
  const [takingOut, setTakingOut] = useState(false);
  useEffect(() => {
    if (!props.asked) return;
    // Delete on one's own message asks only where one may (a guest may not).
    if (props.asked === "delete") setConfirming(removable);
    else if (props.asked === "unpin") setUnpinning(true);
    else if (props.asked === "remind") setCustomReminder(true);
    else if (props.asked === "menu") setMenu(true);
    else {
      const box = tools.current?.getBoundingClientRect();
      setPlace(box ? { position: "fixed", bottom: Math.max(8, window.innerHeight - box.top - 4), right: window.innerWidth - box.right } : {});
      setPicking(true);
    }
    props.onAsked?.();
  }, [props.asked]);
  const tools = useRef<HTMLDivElement>(null);
  // A window its menu opened gives the keys back to the message as it closes, as Slack's.
  const toMessage = () => tools.current?.closest<HTMLElement>("[data-ts]");
  const [place, setPlace] = useState<CSSProperties>({});
  // The reactions' picker opens under the button that opened it, or over it
  // where the window has no room for it, over everything else (the list's
  // edges don't cut it).
  const placeAt = (by: HTMLButtonElement) => {
    const button = by.getBoundingClientRect();
    const right = window.innerWidth - button.right;
    setPlace(
      window.innerHeight - button.bottom > 540
        ? { position: "fixed", top: button.bottom + 4, right, bottom: "auto" }
        : { position: "fixed", bottom: window.innerHeight - button.top + 4, right, top: "auto" },
    );
  };
  // The menu beside its ⋮, placed by its own height once drawn and again as
  // a row comes in later (Under.tsx); on a phone it is a sheet (phone.css).
  const kebab = useRef<HTMLButtonElement>(null);
  const menuBox = useRef<HTMLDivElement>(null);
  const [menuPlace, setMenuPlace] = useState<CSSProperties>({ visibility: "hidden" });
  useLayoutEffect(() => {
    const box = menuBox.current;
    if (!menu || !box || narrow()) return;
    const set = () => {
      const at = kebab.current?.getBoundingClientRect();
      // Its whole height with its edges, scrolled or not.
      if (at) setMenuPlace(besideButton(at, box.offsetWidth, box.scrollHeight + box.offsetHeight - box.clientHeight));
    };
    set();
    const sized = new ResizeObserver(set);
    sized.observe(box);
    return () => sized.disconnect();
  }, [menu]);
  const mine = message.user === actions.me;
  // The thread it begins or is in, or would begin: its replies'
  // notifications are turned on or off from any of its messages, as Slack's
  // menu does, before the first reply too.
  const thread = message.thread || message.ts;
  // What the apps offer on a message.
  const apps = useContext(KitPlaceContext);
  // Who deletes it (guest.ts): a channel's IDs begin with C.
  const guest = useGuest();
  const admin = Boolean(useContext(PeopleContext).users[actions.me]?.is_admin);
  const removable = mayDelete({ mine, admin, guest, inChannel: Boolean(apps?.channel.startsWith("C")) });
  // One's own reply in a channel: sent to the channel as well, or taken out of it.
  const broadcasts = mine && Boolean(message.thread) && message.thread !== message.ts && Boolean(apps?.channel.startsWith("C") && actions.onBroadcast);
  const sentToo = message.subtype === "thread_broadcast";
  const pickShortcut = async (one: { app_id: string; callback_id: string }) => {
    setMenu(false);
    const why = await runShortcut(one, { channel: apps?.channel ?? "", ts: message.ts });
    if (why) apps?.failed(why);
  };
  // Five at first, as Slack's menu shows them; the rest a press away.
  const [allShortcuts, setAllShortcuts] = useState(false);
  const offered = apps?.offers.shortcuts.filter((one) => one.type === "message") ?? [];
  const shortcuts = allShortcuts ? offered : offered.slice(0, 5);
  // Said by their names in the screen's language once read.
  useEmojiNames();
  // 환경설정 › 메시지 및 미디어 "메시지에서 원클릭 반응 표시" (on as it comes).
  const oneClick = useMyPref("quick_reactions") !== "false";
  const reacted = (name: string) => message.reactions?.some((r) => r.name === name && r.users.includes(actions.me)) ?? false;
  return (
    // A tool pressed closes the menu: on a phone the two rise together, the
    // menu under the tools, and what the tool opens stands alone.
    <div className="m-tools" role="toolbar" ref={tools} onClick={(event) => event.target === event.currentTarget && setMenu(false)}>
      {oneClick && quick.map((name) => (
        <button
          key={name}
          type="button"
          className="m-tool"
          aria-label={t("reactWith", { emoji: emojiTitle(name) })}
          onClick={() => (setMenu(false), actions.onReact(message.ts, name, !reacted(name)))}
        >
          <EmojiFace name={name} />
        </button>
      ))}
      <button
        type="button"
        className="m-tool"
        aria-label={t("addReaction")}
        onClick={(event) => {
          placeAt(event.currentTarget);
          setMenu(false);
          setPicking(!picking);
        }}
      >
        <I.Smile size={18} />
      </button>
      {actions.onThread && (
        <button type="button" className="m-tool" aria-label={t("replyInThread")} onClick={() => (setMenu(false), actions.onThread?.(message.ts))}>
          <I.Thread size={18} />
        </button>
      )}
      {actions.onForward && (
        <button type="button" className="m-tool" aria-label={t("forwardMessage")} title={t("forwardMessage")} onClick={() => (setMenu(false), actions.onForward?.(message))}>
          <I.Forward size={18} />
        </button>
      )}
      {actions.onRemind && (
        <button
          type="button"
          className={`m-tool${todo ? " m-tool-on" : ""}`}
          aria-label={t("addTodo")}
          onClick={() => (setMenu(false), actions.onRemind?.(message.ts, todo ? null : undefined))}
        >
          <I.CheckCircle size={18} />
        </button>
      )}
      {(
        <button
          type="button"
          className="m-tool"
          aria-label={t("moreActions")}
          ref={kebab}
          onClick={() => {
            setPicking(false);
            setMenu(!menu);
          }}
        >
          <I.Kebab size={18} />
        </button>
      )}
      {picking && <Catch onClose={() => setPicking(false)} />}
      {picking && (
        <EmojiPicker
          t={t}
          style={place}
          // Closed by Esc, the message it was opened on has the focus again, as Slack's.
          onClose={() => (setPicking(false), tools.current?.closest<HTMLElement>("[data-ts]")?.focus())}
          onPick={(name) => {
            setPicking(false);
            actions.onReact(message.ts, name, !reacted(name));
          }}
        />
      )}
      {menu && <Catch onClose={() => setMenu(false)} />}
      {menu && (
        <div ref={menuBox} className="m-menu" role="menu" style={narrow() ? undefined : menuPlace}>
          {folded && (
            <>
              <button type="button" role="menuitem" onClick={() => { setMenu(false); if (kebab.current) placeAt(kebab.current); setPicking(true); }}>
                <I.Smile size={18} /><span>{t("addReaction")}</span><kbd>R</kbd>
              </button>
              {actions.onThread && (
                <button type="button" role="menuitem" onClick={() => { setMenu(false); actions.onThread?.(message.ts); }}>
                  <I.Thread size={18} /><span>{t("replyInThreadLine")}</span><kbd>T</kbd>
                </button>
              )}
              {actions.onForward && (
                <button type="button" role="menuitem" onClick={() => { setMenu(false); actions.onForward?.(message); }}>
                  <I.Forward size={18} /><span>{t("forwardMessage")}</span><kbd>F</kbd>
                </button>
              )}
              {actions.onRemind && (
                <button type="button" role="menuitem" onClick={() => { setMenu(false); actions.onRemind?.(message.ts, todo ? null : undefined); }}>
                  <I.CheckCircle size={18} /><span>{t("addTodo")}</span><kbd>A</kbd>
                </button>
              )}
              <div className="m-menu-line" role="separator" />
            </>
          )}
          {mine && (
            <button type="button" role="menuitem" onClick={() => { setMenu(false); onEdit(); }}>
              <I.Edit size={18} /><span>{t("editMessage")}</span>
              <kbd>E</kbd>
            </button>
          )}
          {mine && <div className="m-menu-line" role="separator" />}
          {actions.onMarkUnread && (
            <button type="button" role="menuitem" onClick={() => { setMenu(false); actions.onMarkUnread?.(message.ts); }}>
              <I.Unreads size={18} /><span>{t("markUnread")}</span>
              <kbd>U</kbd>
            </button>
          )}
          <button type="button" role="menuitem" onClick={() => { setMenu(false); actions.onSave(message.ts, !message.saved); }}>
            <I.Bookmark size={18} /><span>{message.saved ? t("removeSaved") : t("saveForLater")}</span>
            <kbd>⇧⌘S</kbd>
          </button>
          {actions.onRemind && (
            <SubmenuRow open={reminding} onOpen={() => setReminding(true)} onClose={() => setReminding(false)} row={<><I.Clock size={18} /><span>{t("addReminder")}</span><I.CaretRight size={14} /></>}>
                <Submenu>
                  {reminderChoices(t, props.language).map(([label, due]) => (
                    <button key={label} type="button" role="menuitem" onClick={() => { setMenu(false); setReminding(false); actions.onRemind?.(message.ts, due); }}>
                      <span>{label}</span>
                    </button>
                  ))}
                  <button type="button" role="menuitem" onClick={() => { setMenu(false); setReminding(false); setCustomReminder(true); }}>
                    <span>{t("customEllipsis")}</span>
                    <kbd>M</kbd>
                  </button>
                </Submenu>
            </SubmenuRow>
          )}
          {thread && apps?.channel && <FollowItem t={t} channel={apps.channel} ts={thread} onClose={() => setMenu(false)} />}
          {(actions.onCopyLink || message.text) && <div className="m-menu-line" role="separator" />}
          {actions.onCopyLink && (
            <button type="button" role="menuitem" onClick={() => { setMenu(false); actions.onCopyLink?.(message.ts); }}>
              <I.LinkIcon size={18} /><span>{t("copyLink")}</span>
              <kbd>L</kbd>
            </button>
          )}
          {message.text && (
            <button type="button" role="menuitem" onClick={() => { setMenu(false); void copyText(plainLines(message.text, apps?.names ?? {})); }}>
              <I.TextField size={18} /><span>{t(narrow() ? "copyWords" : "copyMessage")}</span>
              {!narrow() && <kbd>⌘C</kbd>}
            </button>
          )}
          <div className="m-menu-line" role="separator" />
          {!guest && apps?.channel && (
            <>
              <button type="button" role="menuitem" onClick={() => (setMenu(false), setCoding(true))}><I.Code size={18} /><span>{t("codeChannelMake")}</span></button>
              <div className="m-menu-line" role="separator" />
            </>
          )}
          <SubmenuRow open={organizing} onOpen={() => setOrganizing(true)} onClose={() => setOrganizing(false)} row={<><span>{t("organize")}</span><I.CaretRight size={14} /></>}>
            <Submenu>
              <button type="button" role="menuitem" onClick={() => { setMenu(false); setOrganizing(false); if (message.pinnedBy) setUnpinning(true); else actions.onPin(message.ts, true); }}>
                <I.Pin size={18} /><span>{t(pinWord(Boolean(message.pinnedBy), apps?.channel ?? ""))}</span>
                <kbd>P</kbd>
              </button>
              {message.text && (
                <button type="button" role="menuitem" onClick={() => { setMenu(false); setOrganizing(false); setListing(true); }}>
                  <I.ListTable size={18} /><span>{t("addToList")}</span>
                  <kbd>V</kbd>
                </button>
              )}
            </Submenu>
          </SubmenuRow>
          <SubmenuRow open={connecting} onOpen={() => setConnecting(true)} onClose={() => setConnecting(false)} row={<><span>{t("connectToApps")}</span><I.CaretRight size={14} /></>}>
            <Submenu>
              {shortcuts.map((one) => (
                <button key={`${one.app_id}-${one.callback_id}`} type="button" role="menuitem" onClick={() => pickShortcut(one)}>
                  <span>{one.name}</span>
                  <small className="m-dim">{apps?.offers.apps.find((app) => app.id === one.app_id)?.name}</small>
                </button>
              ))}
              <button type="button" role="menuitem" onClick={() => (offered.length > shortcuts.length ? setAllShortcuts(true) : (setMenu(false), broadcast({ type: "open_tools", open: "apps" })))}>
                <span>{t("moreShortcuts")}</span>
              </button>
            </Submenu>
          </SubmenuRow>
          {broadcasts && <div className="m-menu-line" role="separator" />}
          {broadcasts && (
            <button type="button" role="menuitem" onClick={() => { setMenu(false); if (sentToo) setTakingOut(true); else actions.onBroadcast?.(message, true); }}>
              <span>{t(sentToo ? "replyOutOfChannel" : "replyToChannel")}</span>
            </button>
          )}
          {removable && <div className="m-menu-line" role="separator" />}
          {removable && (
            <button
              type="button"
              role="menuitem"
              className="m-danger"
              onClick={() => {
                setMenu(false);
                setConfirming(true);
              }}
            >
              <span>{t("deleteMessage")}</span>
              <kbd>delete</kbd>
            </button>
          )}
        </div>
      )}
      {coding && apps && <CodeChannelNew t={t} language={props.language} message={message} channel={apps.channel} me={actions.me} names={apps.names} onClose={() => setCoding(false)} />}
      {listing && <AddToList t={t} message={message} channel={apps?.channel ?? ""} me={actions.me} names={apps?.names ?? {}} onClose={() => setListing(false)} />}
      {customReminder && (
        <CustomTime
          t={t}
          title={t("reminderTitle")}
          reminder
          onClose={() => setCustomReminder(false)}
          onPick={(due) => {
            setCustomReminder(false);
            actions.onRemind?.(message.ts, due);
          }}
        />
      )}
      {unpinning && (
        <Confirm t={t} back={toMessage} title={t("unpinTitle")} help={t("unpinAsk")} yes={t("unpinTitle")} onClose={() => setUnpinning(false)}
          onYes={() => {
            setUnpinning(false);
            actions.onPin(message.ts, false);
          }}>
          <MessageCard name={message.name} at={when(message.ts)} text={message.text} language={props.language} />
        </Confirm>
      )}
      {confirming && (
        <Confirm
          t={t}
          title={t("deleteMessagePlain")}
          help={t("deleteConfirm")}
          yes={t("delete")}
          danger
          back={toMessage}
          onClose={() => setConfirming(false)}
          onYes={() => {
            setConfirming(false);
            actions.onDelete(message.ts);
          }}
        >
          <MessageCard name={message.name} at={when(message.ts)} text={message.text} language={props.language} />
        </Confirm>
      )}
      {takingOut && (
        <Confirm t={t} back={toMessage} title={t("outOfChannelTitle")} help={t("outOfChannelAsk")} yes={t("outOfChannelYes")} onClose={() => setTakingOut(false)}
          onYes={() => (setTakingOut(false), actions.onBroadcast?.(message, false))}>
          <MessageCard name={message.name} at={when(message.ts)} text={message.text} language={props.language} />
        </Confirm>
      )}
    </div>
  );
}


/** Pinning a message, as Slack's words say it where it is: a channel's, or
 * a direct or group direct message's ("this conversation"). */
function pinWord(pinned: boolean, conversation: string): "pinToChannel" | "unpinFromChannel" | "pinToConversation" | "unpinFromConversation" {
  const channel = !/^[DG]/.test(conversation);
  return pinned ? (channel ? "unpinFromChannel" : "unpinFromConversation") : channel ? "pinToChannel" : "pinToConversation";
}

/** Following a thread from its first message, or no more — its words to follow and bell the thread's ⋮'s own. */
export function FollowItem({ t, channel, ts, onClose, follow = "followThread", plain }: { t: Words; channel: string; ts: string; onClose: () => void; follow?: Word; plain?: boolean }) {
  const [follows, setFollows] = useState<boolean | null>(null);
  useEffect(() => {
    let alive = true;
    void callMethod("subscriptions.thread.get", { channel, thread_ts: ts }).then((answer) => alive && answer.ok && setFollows(Boolean((answer.subscription as { subscribed?: boolean }).subscribed)));
    return () => {
      alive = false;
    };
  }, [channel, ts]);
  if (follows === null) return null;
  return (
    <button type="button" role="menuitem" onClick={() => (onClose(), void act(follows ? "subscriptions.thread.remove" : "subscriptions.thread.add", { channel, thread_ts: ts }))}>
      {!plain && (follows ? <I.BellOff size={18} /> : <I.Bell size={18} />)}<span>{t(follows ? "leaveThread" : follow)}</span>
    </button>
  );
}

/** The thread opened by a key has the focus on its first message as it shows, as Slack's: looked for a few frames,
 * the thread's messages drawn as they are read. */
export function focusThread(root: string, tries = 60) {
  requestAnimationFrame(() => {
    const first = document.querySelector<HTMLElement>(`.m-thread-body [data-ts="${CSS.escape(root)}"], .m-thread-body [data-ts]`);
    if (first) first.focus({ preventScroll: true });
    else if (tries > 0) focusThread(root, tries - 1);
  });
}

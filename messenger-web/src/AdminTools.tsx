// The rail's 관리자 (Admin): for a workspace's administrators, under the tabs
// and a line, a gear whose window "관리자 도구" shows over the screen beside it
// while the pointer rests on it, and stays — the focus on its first item — as
// it is pressed, or as 도구 및 설정 › 관리자 도구 asks for it. Its rows open
// the admin pages: the workspace's settings; its editing (name and URL, icon,
// emoji, automated messages, statuses, channel prefixes); then its
// administration — the security advisor with how many of its cards want a look
// (a dot on the gear), analytics, apps and automations, people and access,
// data exports. What has nothing behind it here — a plan and its billing, an AI's
// analytics — isn't shown. An organization of several workspaces has none: its
// tools are the menu's (ToolsSubmenu.tsx).
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import "./adminTools.css";

import type { AdminPart } from "./admin/AdminPage";
import { useAdviceCount } from "./adviceCount";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { focusFirstItem } from "./menuKeys";
import { useMyPref } from "./myPrefs";
import { narrow } from "./phone";
import { Submenu, SubmenuRow } from "./Submenu";
import { Catch } from "./Under";
import { formatNumber, type Word, type Words } from "./words";

// How long the pointer rests on the gear before its window comes, and how
// long it may be off both on its way from one to the other (RailPeek.tsx's).
const RESTS = 300;
const CROSSES = 120;

type Row = [Word, () => void];
const open = (part: AdminPart, tab?: string) => () => broadcast({ type: "open_admin", part, ...(tab && { tab }) });
const workflows = () => broadcast({ type: "open_tools", open: "" });

// How many gears are drawn: where none is (a phone, the simplified layout),
// 도구 및 설정 › 관리자 도구 opens the admin pages themselves.
let drawn = 0;
/** Whether a gear is there to open its window. */
export const railAdminDrawn = () => drawn > 0;

/** The gear under the rail's tabs, with the line over it, and its window. */
export function RailAdmin({ t }: { t: Words }) {
  useEffect(() => {
    drawn += 1;
    return () => void (drawn -= 1);
  }, []);
  const previews = useMyPref("tab_previews") !== "false";
  // Shown by the pointer resting (a preview), or pressed: kept, its focus in it.
  const [shown, setShown] = useState<"" | "peek" | "pressed">("");
  const button = useRef<HTMLButtonElement>(null);
  const advice = useAdviceCount();
  useEffect(() => void (shown && advice.again()), [shown]);
  const timer = useRef(0);
  const soon = (run: () => void, wait: number) => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(run, wait);
  };
  useEffect(() => () => window.clearTimeout(timer.current), []);
  const close = () => (window.clearTimeout(timer.current), setShown(""));
  const press = () => (window.clearTimeout(timer.current), setShown("pressed"));
  useLive((event) => event.type === "open_admin_tools" && press());
  // Esc takes the preview away, as a tab's (the pressed one's catch closes it).
  useEffect(() => {
    if (shown !== "peek") return;
    const key = (event: KeyboardEvent) => event.key === "Escape" && (event.stopPropagation(), close());
    window.addEventListener("keydown", key, true);
    return () => window.removeEventListener("keydown", key, true);
  }, [shown]);
  const leaves = () => shown === "peek" && soon(() => setShown(""), CROSSES);
  return (
    <>
      <hr className="m-rail-line" aria-hidden="true" />
      <button ref={button} type="button" className="m-rail-tab m-rail-admin" aria-haspopup="menu" aria-expanded={Boolean(shown)}
        onClick={() => (shown === "pressed" ? close() : press())}
        onPointerEnter={(event) => previews && event.pointerType === "mouse" && !narrow() && !shown && soon(() => setShown("peek"), RESTS)}
        onPointerLeave={() => (shown ? leaves() : window.clearTimeout(timer.current))}>
        <span className="m-rail-tab-icon"><I.Gear />{advice.count > 0 && <span className="m-rail-badge m-rail-dot" aria-hidden="true" />}</span>
        <span className="m-rail-label">{t("railAdmin")}</span>
      </button>
      {shown && button.current && (
        <AdminToolsWindow t={t} at={button.current.getBoundingClientRect()} pressed={shown === "pressed"} advice={advice.count} onClose={close}
          onEscape={() => (close(), button.current?.focus())}
          onEnter={() => window.clearTimeout(timer.current)} onLeave={leaves} />
      )}
    </>
  );
}

/** The window: its head, then its rows, beside the gear and as low as the window takes it whole (4 from its foot). */
function AdminToolsWindow(o: { t: Words; at: DOMRect; pressed: boolean; advice: number; onClose: () => void; onEscape: () => void; onEnter: () => void; onLeave: () => void }) {
  const { t } = o;
  const own = useRef<HTMLDivElement>(null);
  // Placed before it is drawn, so its first item can take the focus at once.
  const [place, setPlace] = useState<CSSProperties>({ insetInlineStart: sidesOf(o.at).end + 6, insetBlockStart: o.at.top - 44 });
  const [deep, setDeep] = useState("");
  useLayoutEffect(() => {
    const box = own.current;
    if (!box) return;
    setPlace({ insetInlineStart: sidesOf(o.at).end + 6, insetBlockStart: Math.max(10, Math.min(o.at.top - 44, window.innerHeight - 4 - box.offsetHeight)) });
    if (o.pressed) focusFirstItem(box.querySelector(".m-admin-tools-menu"));
  }, [o.pressed]);
  const run = (go: () => void) => () => (o.onClose(), go());
  const item = ([word, go]: Row, icon?: ReactNode) => (
    <button key={word} type="button" role="menuitem" onClick={run(go)}>
      {icon && <span className="m-admin-tools-icon">{icon}</span>}
      <span>{t(word)}</span>
    </button>
  );
  const sub = (id: string, word: Word, rows: Row[], icon?: ReactNode) => (
    <SubmenuRow key={id} open={deep === id} onOpen={() => setDeep(id)} onClose={() => setDeep("")}
      row={<>{icon && <span className="m-admin-tools-icon">{icon}</span>}<span>{t(word)}</span><I.CaretRight size={15} /></>}>
      <Submenu className="m-admin-tools-sub">{rows.map((row) => item(row))}</Submenu>
    </SubmenuRow>
  );
  return (
    <>
      {o.pressed && <Catch onClose={o.onClose} />}
      <div ref={own} className="m-admin-tools" role="dialog" aria-label={t("adminToolsHead")} style={place} onPointerEnter={o.onEnter} onPointerLeave={o.onLeave}
        // Esc gives the focus back to the gear, as a window closed by it does.
        onKeyDown={(event) => event.key === "Escape" && !event.defaultPrevented && (event.stopPropagation(), event.preventDefault(), o.onEscape())}>
        <div className="m-admin-tools-head">{t("adminToolsHead")}</div>
        {/* A menu, its keys the menus' (menuKeys.ts), once pressed: a preview takes no focus. */}
        <div className="m-menu m-admin-tools-menu" role={o.pressed ? "menu" : "group"} aria-label={t("adminToolsHead")}>
          {item(["workspaceSettings", open("rules")], <I.External size={16} />)}
          {sub("edit", "editWorkspace", [
            ["nameAndUrl", open("about")], ["customizeIcon", open("customize", "icon")], ["customizeEmoji", open("customize", "emoji")],
            ["autoReplies", open("customize", "replies")], ["statusesRow", open("customize", "status")], ["prefixTitle", open("customize", "prefixes")],
          ], <I.Edit size={16} />)}
          <div className="m-menu-line" role="separator" />
          <div className="m-menu-group">{t("adminTitle")}</div>
          <button type="button" role="menuitem" onClick={run(open("advisor"))}>
            <span>{t("advTitle")}</span>
            {o.advice > 0 && <span className="m-admin-tools-count" title={t("advCount", { count: o.advice })}>{formatNumber(o.advice)}</span>}
          </button>
          {sub("analytics", "analyticsMenu", [["anOverview", open("analytics")], ["analyticsMembersRow", open("analyticsMembers")], ["anChannels", open("analyticsChannels")]])}
          {sub("apps", "appsAutomations", [["installedAppsRow", open("apps", "installed")], ["manageWorkflows", workflows]])}
          {sub("people", "peopleAccess", [["manageChannels", open("channels")], ["adminMembersTitle", open("members")], ["manageRoles", open("accountTypes")], ["externalInvites", open("connections")]])}
          {item(["dataExports", open("export")])}
        </div>
      </div>
    </>
  );
}

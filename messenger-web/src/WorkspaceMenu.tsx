// The menu of the workspace's name, as Slack's: inviting, the preferences,
// the tools and, for its administrators, its settings and management; then
// the desktop app, the phone and, in a browser, the server's start screen;
// last, signing out. A reader in more than one workspace of the organization
// sees the organization's, as Slack's Grid: its name heads the sidebar, and
// its first row opens the workspaces to keep the sidebar to — all of them,
// or one.
import { useEffect, useState } from "react";
import { agentConnectFromHere, showsAgentConnectLine } from "@leafen/shared-web/agentConnect";
import { agentConnectLine } from "@leafen/shared-web/agentConnectLine";
import { inAppWindow } from "@leafen/shared-web/appWindow";
import { serverAdminFromHere, useServerAdministrator } from "@leafen/shared-web/serverAdministrator";
import { showsStartScreenLine, START_SCREEN_PATH } from "@leafen/shared-web/startScreen";

import type { AdminPart } from "./admin/AdminPage";
import { AdminPlaceDialog } from "./AdminPlaceDialog";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { focusFirstItem } from "./menuKeys";
import { MobileApp } from "./MobileApp";
import { orgShown } from "./usePlaceView";
import { PlaceDirectory } from "./PlaceDirectory";
import type { Place } from "./sidebar";
import { initials, WorkspaceIcon } from "./ui";
import type { Word, Words } from "./words";
import { Submenu, SubmenuRow } from "./Submenu";
import { useSignOut } from "./useSignOut";

const go = (part: AdminPart, place?: string) => () => broadcast({ type: "open_admin", part, ...(place && { place }) });
const tools = (open: string) => () => broadcast({ type: "open_tools", open });
// The Leafen app on this computer, opening the place shown here; it asks
// for the browser's sign-in where it isn't signed in (web/src/lib/openInApp.ts).
const openDesktopApp = () => window.location.assign(`leafen://open?url=${encodeURIComponent(window.location.href)}&signin=browser`);

export function WorkspaceMenu({ t, workspace, admin, guest, analytics, org, places, view, onView, allPlaces, onShown }: {
  t: Words;
  workspace: string;
  admin: boolean;
  // A guest invites nobody, builds no workflow, installs no app and adds no
  // emoji (guest.ts).
  guest?: boolean;
  // Whether the reader may see the workspace's analytics.
  analytics: boolean;
  org?: string;
  places?: Place[];
  view?: string;
  onView?: (place: string) => void;
  allPlaces?: Place[];
  onShown?: (ids: string[]) => void;
}) {
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState(false);
  const [finding, setFinding] = useState(false);
  const [deep, setDeep] = useState(false);
  const [which, setWhich] = useState(false);
  const [mobile, setMobile] = useState(false);
  // A Grid's workspace page asked for: the workspace it is of, picked first.
  const [asking, setAsking] = useState<{ part: AdminPart; title: Word } | null>(null);
  // The switcher opened by its key, its first row to take the focus.
  const [switching, setSwitching] = useState(false);
  const leaving = useSignOut(t);
  // The server's administrator goes on to the server's management page from the tools' end.
  const serverAdmin = useServerAdministrator();
  const close = () => (setOpen(false), setDeep(false), setWhich(false));
  const several = (allPlaces?.length ?? places?.length ?? 0) > 1;
  // What heads the sidebar: the organization, or the workspace it keeps to.
  const owner = orgShown(workspace, org, several ? 2 : 1);
  const kept = several ? places?.find((one) => one.id === view) : undefined;
  const head = kept?.name ?? owner;
  const item = (word: Word, run: () => void) => <button key={word} type="button" role="menuitem" onClick={() => (close(), run())}><span>{t(word)}</span></button>;
  const group = (label: Word, items: [Word, () => void][]) => (
    <div key={label} role="group" aria-label={t(label)}>
      <div className="m-menu-group">{t(label)}</div>
      {items.map(([word, run]) => item(word, run))}
    </div>
  );
  const pick = (place: string) => (close(), onView?.(place));
  // A guest's tools are the analytics alone, where they see them. Apps are
  // the tools' tab's, as Slack's menu has no row for them.
  const toolItems: [Word, () => void][] = [
    ...(guest ? [] : [["customizeWorkspace", () => broadcast({ type: "add_emoji" })], ["wfBuilder", tools("")]] as [Word, () => void][]),
    ...(analytics ? [["permAnalytics", go("analytics")] as [Word, () => void]] : []),
  ];
  // The workspaces' keys (useShortcuts.ts), on the switcher's list: every
  // workspace first, then each.
  const list = ["", ...(places ?? []).map((one) => one.id)];
  useLive((event) => {
    if (!several) return;
    if (event.type === "step_workspace") {
      const at = list.indexOf(kept?.id ?? "");
      pick(list[(at + Number(event.by) + list.length) % list.length]);
    } else if (event.type === "pick_workspace" && list[Number(event.at)] !== undefined) pick(list[Number(event.at)]);
    else if (event.type === "open_workspace_switcher") (setOpen(true), setWhich(true), setSwitching(true));
  });
  useEffect(() => {
    if (!switching || !which) return;
    setSwitching(false);
    focusFirstItem(document.querySelector(".m-places-menu"));
  }, [switching, which]);
  const card = (
    <div className="m-workspace-card"><span className="m-workspace-icon">{several ? initials(owner) : <WorkspaceIcon workspace={owner} />}</span><span><strong>{owner}</strong><small>{window.location.host}</small></span></div>
  );
  return (
    <span className="m-menu-holder m-workspace-holder">
      <button type="button" className={`m-workspace-name${kept ? " m-workspace-kept" : ""}`} aria-label={t("workspaceActions", { workspace: head })} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span>{head}</span>
        <I.Caret size={16} />
      </button>
      {/* Launching one of theirs opens the messages as they were, as Slack's "Launch in Slack" does: the sidebar keeps to what the reader chose. */}
      {finding && <PlaceDirectory t={t} org={owner} onClose={() => setFinding(false)} onOpen={() => setFinding(false)} />}
      {editing && (
        <ShownPlaces t={t} org={owner} all={allPlaces ?? places ?? []} shown={places ?? []} onClose={() => setEditing(false)} onSave={(ids) => (setEditing(false), onShown?.(ids), window.location.reload())} />
      )}
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={close} />
          <div className="m-menu m-workspace-menu" role="menu" onKeyDown={(event) => event.key === "Escape" && close()}>
            {several ? (
              <SubmenuRow open={which} onOpen={() => setWhich(true)} onClose={() => setWhich(false)} rowClass="m-workspace-card-row"
                row={<>{card}<I.CaretRight size={14} /></>}>
                  <Submenu className="m-submenu-right m-places-menu">
                    <button type="button" role="menuitemradio" aria-checked={!kept} className="m-place-row" onClick={() => pick("")}>
                      <span className="m-place-check">{!kept && <I.Check size={14} />}</span>
                      <span className="m-place-icon m-place-count">{places?.length}</span>
                      <span className="m-place-text"><strong>{t("allWorkspaces", { count: String(places?.length ?? 0) })}</strong></span>
                    </button>
                    {places?.map((place) => (
                      <button key={place.id} type="button" role="menuitemradio" aria-checked={kept?.id === place.id} className="m-place-row" onClick={() => pick(place.id)}>
                        <span className="m-place-check">{kept?.id === place.id && <I.Check size={14} />}</span>
                        <span className="m-place-icon"><PlaceIcon place={place} /></span>
                        <span className="m-place-text"><strong>{place.name}</strong>{place.domain && <small>{place.domain}</small>}</span>
                      </button>
                    ))}
                    <div className="m-menu-line" role="separator" />
                    <button type="button" role="menuitem" onClick={() => (close(), setEditing(true))}><span>{t("editWorkspaces")}</span></button>
                  </Submenu>
              </SubmenuRow>
            ) : card}
            {!guest && <div className="m-menu-line" role="separator" />}
            {!guest && <button type="button" role="menuitem" onClick={() => (close(), broadcast({ type: "open_invite" }))}><span>{t("inviteToTeam", { workspace: owner })}</span></button>}
            <div className="m-menu-line" role="separator" />
            {item("preferences", () => broadcast({ type: "open_preferences" }))}
            {(toolItems.length > 0 || admin || serverAdmin) && (
              <SubmenuRow open={deep} onOpen={() => setDeep(true)} onClose={() => setDeep(false)} row={<><span>{t("toolsAndSettings")}</span><I.CaretRight size={14} /></>}>
                <Submenu className="m-submenu-right">
                  {toolItems.length > 0 && group("menuTools", toolItems)}
                  {admin && toolItems.length > 0 && <div className="m-menu-line" role="separator" />}
                  {admin && (
                    <div role="group" aria-label={t("adminSettings")}>
                      <div className="m-menu-group">{t("adminSettings")}</div>
                      {/* A Grid's organization first, as Slack's "조직 – <name>": its workspaces, made there. */}
                      {several && <button type="button" role="menuitem" onClick={() => (close(), go("workspaces")())}><span>{t("orgSettingsRow", { org: owner })}</span></button>}
                      {item("workspaceSettings", several ? () => setAsking({ part: "rules", title: "workspaceSettings" }) : go("rules"))}
                      {item("editWorkspaceDetails", several ? () => setAsking({ part: "about", title: "editWorkspaceDetails" }) : go("about"))}
                    </div>
                  )}
                  {admin && <div className="m-menu-line" role="separator" />}
                  {admin && group("adminTitle", [["manageExternalInvites", go("connections")], ["adminMembersTitle", go("members")], ["adminApps", go("apps")],
                    ["manageWorkflows", tools("")]])}
                  {serverAdmin && (admin || toolItems.length > 0) && <div className="m-menu-line" role="separator" />}
                  {serverAdmin && item("serverAdmin", () => window.location.assign(serverAdminFromHere()))}
                </Submenu>
              </SubmenuRow>
            )}
            {several && <div className="m-menu-line" role="separator" />}
            {several && item("joinOrLeaveWorkspaces", () => setFinding(true))}
            <div className="m-menu-line" role="separator" />
            {!inAppWindow() && (
              <button type="button" role="menuitem" onClick={() => (close(), openDesktopApp())}>
                <span>{t("openDesktopApp")}</span><I.Computer size={16} />
              </button>
            )}
            <button type="button" role="menuitem" onClick={() => (close(), setMobile(true))}>
              <span>{t("getMobileApp")}</span><I.Phone size={16} />
            </button>
            {showsAgentConnectLine() && (
              <button type="button" role="menuitem" data-agent-connect onClick={() => (close(), window.location.assign(agentConnectFromHere()))}>
                <span>{agentConnectLine()}</span>
              </button>
            )}
            {showsStartScreenLine() && item("startScreen", () => window.location.assign(START_SCREEN_PATH))}
            <div className="m-menu-line" role="separator" />
            {item("signOut", leaving.signOut)}
          </div>
        </>
      )}
      {mobile && <MobileApp t={t} workspace={owner} onClose={() => setMobile(false)} />}
      {asking && (
        <AdminPlaceDialog t={t} title={t(asking.title)} places={allPlaces ?? places ?? []} onClose={() => setAsking(null)}
          onOpen={(place) => (setAsking(null), go(asking.part, place)())} />
      )}
      {leaving.asking}
    </span>
  );
}

/** A workspace's picture, else its initials (not the open workspace's). */
export function PlaceIcon({ place }: { place: Place }) {
  return place.icon ? <img src={place.icon} alt="" aria-hidden="true" /> : <>{initials(place.name)}</>;
}

/** The line under the sidebar's head while it keeps to one workspace, as
 * Slack's Grid: what it shows, and the way back to every workspace. */
export function PlaceBanner({ t, onAll }: { t: Words; onAll: () => void }) {
  return (
    <div className="m-place-banner">
      {t("onlyThisWorkspace")}{" "}
      <button type="button" className="m-place-all" onClick={onAll}>{t("showAllChannels")}</button>
    </div>
  );
}

/** "Edit and reorder workspaces", as Slack's: the workspaces shown, each
 * dragged into place or removed, others added from a search; saving reloads. */
function ShownPlaces({ t, org, all, shown, onClose, onSave }: {
  t: Words;
  org: string;
  all: Place[];
  shown: Place[];
  onClose: () => void;
  onSave: (ids: string[]) => void;
}) {
  const [list, setList] = useState<string[]>(shown.map((one) => one.id));
  const [typed, setTyped] = useState("");
  const [finding, setFinding] = useState(false);
  const [dragged, setDragged] = useState("");
  const changed = list.join(",") !== shown.map((one) => one.id).join(",");
  const named = (id: string) => all.find((one) => one.id === id);
  const found = all.filter((one) => one.name.toLowerCase().includes(typed.trim().toLowerCase()));
  return (
    <div className="m-modal-back" role="presentation" onClick={onClose}>
      <div className="m-modal m-shown-places" role="dialog" aria-label={t("showWorkspacesIn", { org })} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("showWorkspacesIn", { org })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-place-picker">
          <label className="m-shown-find">
            <I.Search size={16} />
            <input value={typed} placeholder={t("addAWorkspace")} onFocus={() => setFinding(true)} onBlur={() => window.setTimeout(() => setFinding(false), 150)} onChange={(event) => setTyped(event.target.value)} />
          </label>
          {finding && (
            <div className="m-place-picker-list" role="listbox">
              {found.map((one) => (
                <button
                  key={one.id}
                  type="button"
                  role="option"
                  aria-selected={list.includes(one.id)}
                  disabled={list.includes(one.id)}
                  onMouseDown={(event) => event.preventDefault()}
                  onClick={() => (setList((now) => [...now, one.id]), setTyped(""))}
                >
                  <span className="m-place-chip-icon"><PlaceIcon place={one} /></span>
                  <span>{one.name}</span>
                  {list.includes(one.id) && <small className="m-shown-already">{t("alreadyShown")}</small>}
                </button>
              ))}
            </div>
          )}
        </div>
        <div className="m-shown-list" role="list">
          {list.map((id) => {
            const place = named(id);
            if (!place) return null;
            return (
              <div
                key={id}
                role="listitem"
                className="m-shown-row"
                draggable
                onDragStart={() => setDragged(id)}
                onDragOver={(event) => {
                  event.preventDefault();
                  if (!dragged || dragged === id) return;
                  setList((now) => {
                    const next = now.filter((one) => one !== dragged);
                    next.splice(next.indexOf(id), 0, dragged);
                    return next;
                  });
                }}
                onDragEnd={() => setDragged("")}
              >
                <span className="m-shown-grip" aria-hidden="true">⠿</span>
                <span className="m-place-icon"><PlaceIcon place={place} /></span>
                <strong>{place.name}</strong>
                {list.length > 1 && <button type="button" className="m-outline m-shown-remove" onClick={() => setList((now) => now.filter((one) => one !== id))}>{t("remove")}</button>}
              </div>
            );
          })}
        </div>
        <div className="m-dialog-foot">
          <span />
          <span className="m-dialog-buttons">
            <button type="button" className="m-plain" disabled={!changed} onClick={() => onSave(list)}>{t("saveAndReload")}</button>
            <button type="button" className="m-outline" onClick={onClose}>{t("cancel")}</button>
          </span>
        </div>
      </div>
    </div>
  );
}

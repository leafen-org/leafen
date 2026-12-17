// The organization's workspace directory, as Slack's Grid opens it from
// "Join or leave workspaces": a page of its own with the workspaces a person
// is in, to launch, and those they may find, to join or ask to join; a
// search by a workspace's name or a coworker's; a card opened for a
// workspace's facts. Slack opens it in a tab of its own; here it lies over
// the client, closed back to it.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import { initials } from "./ui";
import type { Words } from "./words";

type Found = {
  id: string;
  name: string;
  domain?: string;
  description?: string;
  icon?: { image_132?: string };
  discoverability: string;
  is_member: boolean;
  member_count: number;
  admins?: string[];
  // One the person's email address lets them into (an approved domain).
  can_join?: boolean;
};

// Whether the line on what a workspace is was closed, on this browser.
const BANNER_KEY = "messenger.placeDirectoryBanner";

function Icon({ one }: { one: Found }) {
  return one.icon?.image_132 ? <img src={one.icon.image_132} alt="" aria-hidden="true" /> : <>{initials(one.name)}</>;
}

export function PlaceDirectory({ t, org, onClose, onOpen, onJoined }: {
  t: Words; org: string; onClose: () => void; onOpen: (id: string) => void;
  // Where a workspace just joined goes: by default the screen read again.
  onJoined?: (id: string) => void;
}) {
  const [found, setFound] = useState<Found[] | null>(null);
  const [why, setWhy] = useState("");
  const [busy, setBusy] = useState("");
  const [asked, setAsked] = useState<string[]>([]);
  const [query, setQuery] = useState("");
  const [hinting, setHinting] = useState(false);
  const [shown, setShown] = useState<Found | null>(null);
  const [banner, setBanner] = useState(() => localStorage.getItem(BANNER_KEY) !== "closed");
  // The list as the search reads it, read again as it is typed.
  useEffect(() => {
    let gone = false;
    const timer = window.setTimeout(async () => {
      const answer = await callMethod("workspaces.list", query.trim() ? { query: query.trim() } : {});
      if (gone) return;
      if (answer.ok) setFound(answer.teams as Found[]);
      else setWhy(answer.error);
    }, query ? 200 : 0);
    return () => {
      gone = true;
      window.clearTimeout(timer);
    };
  }, [query]);
  useEffect(() => {
    const key = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      if (shown) setShown(null);
      else onClose();
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [shown, onClose]);
  // Joining an open one, asking to join one found by request, or leaving
  // one: the screen read again once it changed, or the request said sent.
  const act = async (method: "workspaces.join" | "workspaces.request" | "workspaces.leave", id: string) => {
    setBusy(id);
    const answer = await callMethod(method, { team_id: id });
    setBusy("");
    if (!answer.ok) return setWhy(answer.error);
    if (method === "workspaces.request") setAsked((now) => [...now, id]);
    else if (method === "workspaces.join" && onJoined) onJoined(id);
    else window.location.reload();
  };
  const mine = found?.filter((one) => one.is_member) ?? [];
  const others = found?.filter((one) => !one.is_member) ?? [];
  // What a workspace offers the person: launching theirs, joining an open
  // one, asking to join one by request; one by invitation alone says so.
  const way = (one: Found) =>
    one.is_member ? (
      <button type="button" className="m-green" onClick={() => onOpen(one.id)}>{t("launchWorkspace")}</button>
    ) : one.discoverability === "open" || one.can_join ? (
      <button type="button" className="m-green" disabled={busy === one.id} onClick={() => void act("workspaces.join", one.id)}>{t("join")}</button>
    ) : one.discoverability === "invite_only" ? (
      <button type="button" className="m-outline" disabled={busy === one.id || asked.includes(one.id)} onClick={() => void act("workspaces.request", one.id)}>
        {t(asked.includes(one.id) ? "requestSent" : "requestToJoin")}
      </button>
    ) : (
      <small className="m-found-closed">{t("byInviteOnly")}</small>
    );
  const card = (one: Found) => (
    <li key={one.id} className="m-found-place">
      <button type="button" className="m-found-open" aria-label={t("viewWorkspaceInfo")} onClick={() => setShown(one)} />
      <div className="m-found-head">
        <span className="m-found-icon"><Icon one={one} /></span>
        <span><strong>{one.name}</strong><small>{t("activeMembers", { count: String(one.member_count) })}</small></span>
      </div>
      <p>{one.description}</p>
      <span className="m-found-way">{way(one)}</span>
    </li>
  );
  return (
    <div className="m-placedir" role="dialog" aria-label={t("placeDirectory")}>
      <header className="m-placedir-bar">
        <span className="m-found-icon m-placedir-org">{initials(org)}</span>
        <span>{t("placeDirectory")}</span>
        <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
      </header>
      <main className="m-placedir-body">
        <h1>{t("workspacesAt", { org })}</h1>
        <div className="m-placedir-search">
          <I.Search size={16} />
          <input
            value={query}
            placeholder={t("search")}
            aria-label={t("searchWorkspaces")}
            onFocus={() => setHinting(true)}
            onBlur={() => setHinting(false)}
            onChange={(event) => setQuery(event.target.value)}
          />
          {hinting && !query && <p className="m-placedir-hint">{t("searchWorkspacesHint")}</p>}
        </div>
        {why && <p className="m-field-error" role="alert">{whyWords(t, why)}</p>}
        {banner && !query && (
          <section className="m-placedir-banner">
            <h2>{t("whatIsWorkspace")}</h2>
            <p>{t("whatIsWorkspaceBody")}</p>
            <button
              type="button"
              className="m-icon-button"
              aria-label={t("close")}
              onClick={() => (localStorage.setItem(BANNER_KEY, "closed"), setBanner(false))}
            >
              <I.Close size={16} />
            </button>
          </section>
        )}
        {mine.length > 0 && (
          <>
            <h2>{t("yourWorkspaces")}</h2>
            <ul className="m-found-grid" aria-label={t("yourWorkspaces")}>{mine.map(card)}</ul>
          </>
        )}
        {others.length > 0 && (
          <>
            <h2>{t("otherWorkspaces")}</h2>
            <ul className="m-found-grid" aria-label={t("otherWorkspaces")}>{others.map(card)}</ul>
          </>
        )}
        {found && query && found.length === 0 && <p className="m-placedir-none">{t("noWorkspacesFound")}</p>}
      </main>
      {shown && (
        <div className="m-modal-back" role="presentation" onClick={() => setShown(null)}>
          <div className="m-place-info" role="dialog" aria-label={shown.name} onClick={(event) => event.stopPropagation()}>
            <div className="m-place-info-top">
              <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setShown(null)}><I.Close size={18} /></button>
              <span className="m-found-icon m-place-info-icon"><Icon one={shown} /></span>
              <h2>{shown.name}</h2>
              {shown.domain && <small>{shown.domain}</small>}
              <span className="m-found-way">{way(shown)}</span>
            </div>
            <dl>
              {shown.description && (
                <>
                  <dt>{t("aboutWorkspace")}</dt>
                  <dd>{shown.description}</dd>
                </>
              )}
              <dt>{t("activeMembersHead")}</dt>
              <dd>{shown.member_count}</dd>
              {(shown.admins?.length ?? 0) > 0 && (
                <>
                  <dt>{t("workspaceAdmins")}</dt>
                  <dd>{shown.admins!.join(", ")}</dd>
                </>
              )}
            </dl>
            {shown.is_member && mine.length > 1 && (
              <button type="button" className="m-outline m-place-leave" disabled={busy === shown.id} onClick={() => void act("workspaces.leave", shown.id)}>
                {t("leaveWorkspace")}
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

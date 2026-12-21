// The first screen of a server whose messenger has no workspace yet: its
// administrator names one (Slack's "name your workspace" step) — its name
// suggested by their own email domain, whose people may join it by
// themselves if they leave that checked —, and the messenger makes it with
// its general and social channels and the channel they start in; then they
// add people (StartTeam.tsx). Slack's step for one's own name is not asked:
// it is the account's. Anyone else is told it is the administrator's to
// make; once it is there, they come in as it lets them, or by an invitation
// (Joinable.tsx). Each has the account's menu at its top right
// (StartAccount.tsx): the account's settings, the start screen, signing out.
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { whyWords } from "./FailedLine";
import { JoinableWorkspaces, type Joinable } from "./Joinable";
import { StartAccount } from "./StartAccount";
import { AddTeammates } from "./StartTeam";
import type { Words } from "./words";

// A workspace's domain from its name: Latin letters and digits, hyphens
// between words, as Slack suggests one.
function domainFrom(name: string): string {
  const latin = name
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 21)
    .replace(/-+$/g, "");
  return latin || "workspace";
}

const LOOK_AGAIN = 30_000;

/** A server with no workspace yet, for someone who can't make one, or one
 * in none of its workspaces, who finds those they may join: looked at again
 * now and then, and as the tab comes back. */
export function Unmade({ t, onLook }: { t: Words; onLook: () => void }) {
  const [teams, setTeams] = useState<Joinable[] | null>(null);
  const look = useRef(onLook);
  look.current = () => {
    onLook();
    // quiet: unread, the card team.info gave stays, with its check again, and it is asked again in a while.
    void callMethod("workspaces.list").then((answer) => setTeams(answer.ok ? ((answer.teams as Joinable[]) ?? []) : null));
  };
  useEffect(() => {
    look.current();
    const again = setInterval(() => look.current(), LOOK_AGAIN);
    const back = () => document.visibilityState === "visible" && look.current();
    document.addEventListener("visibilitychange", back);
    return () => {
      clearInterval(again);
      document.removeEventListener("visibilitychange", back);
    };
  }, []);
  if (teams) return <><StartAccount t={t} /><JoinableWorkspaces t={t} teams={teams} /></>;
  return (
    <div className="m-start">
      <StartAccount t={t} />
      <div className="m-start-card">
        <h1>{t("noWorkspaceYet")}</h1>
        <p>{t("onlyAdmin")}</p>
        <button type="button" className="m-primary" onClick={() => look.current()}>{t("secWallAgain")}</button>
      </div>
    </div>
  );
}

// The general channel's name from the workspace's, as Slack's is: its words,
// in any script a channel's name may be in, with hyphens between them.
export function generalFrom(name: string): string {
  const whole = name.normalize("NFC");
  // Marks written over or beside letters (Hindi's, Thai's) a name can't hold.
  if (/\p{M}/u.test(whole)) return "";
  const words = whole
    .toLowerCase()
    .replace(/[^\p{Ll}\p{Lo}\p{Lm}\p{N}]+/gu, "-")
    .replace(/^-+|-+$/g, "");
  return [...words].slice(0, 60).join("").replace(/-+$/g, "");
}

// The name Slack suggests: one's own domain's first word, as a name is written.
function suggested(domain: string): string {
  const word = domain.split(".")[0] ?? "";
  return word.charAt(0).toUpperCase() + word.slice(1);
}

/** domain is the maker's own email domain, "" for none or a free one's. */
export function Start({ t, domain: own, onMade }: { t: Words; domain: string; onMade: () => void }) {
  const [name, setName] = useState(() => suggested(own));
  const [byDomain, setByDomain] = useState(true);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState("");
  // Once it is made, people are added to it next.
  const [made, setMade] = useState(false);

  async function make() {
    const trimmed = name.trim();
    if (!trimmed) return;
    setBusy(true);
    setRefusal("");
    const base = domainFrom(trimmed);
    for (let attempt = 0; attempt < 20; attempt += 1) {
      const domain = attempt === 0 ? base : `${base.slice(0, 18)}-${attempt + 1}`;
      const answer = await callMethod("admin.teams.create", {
        team_name: trimmed,
        team_domain: domain,
        general_name: t("generalSuffix", { domain: generalFrom(trimmed) || domain }),
        social_name: t("social"),
        new_name: t("newChannelName"),
        ...(own && byDomain && { signup_by_domain: "true" }),
      }).catch(() => ({ ok: false as const, error: "fetch_failed" }));
      if (answer.ok) {
        setMade(true);
        return;
      }
      if (answer.error === "domain_taken") continue;
      setRefusal(answer.error === "not_an_admin" ? t("onlyAdmin") : answer.error === "fetch_failed" ? t("apiDown") : whyWords(t, answer.error));
      break;
    }
    setBusy(false);
  }

  if (made) return <><StartAccount t={t} /><AddTeammates t={t} domain={own} onDone={onMade} /></>;

  return (
    <div className="m-start">
      <StartAccount t={t} />
      <form
        className="m-start-card"
        onSubmit={(event) => {
          event.preventDefault();
          void make();
        }}
      >
        <h1>{t("nameWorkspace")}</h1>
        <p>{t("workspaceNameHint")}</p>
        <input
          autoFocus
          maxLength={80}
          value={name}
          onChange={(event) => setName(event.target.value)}
          aria-label={t("nameWorkspace")}
        />
        {own && (
          <label className="m-start-check">
            <input type="checkbox" checked={byDomain} onChange={(event) => setByDomain(event.target.checked)} />
            <span>{t("startDomainJoin", { domain: own })}</span>
          </label>
        )}
        <button type="submit" className="m-primary" disabled={busy || !name.trim()}>
          {t("next")}
        </button>
        {refusal && <p className="m-start-error">{refusal}</p>}
      </form>
    </div>
  );
}

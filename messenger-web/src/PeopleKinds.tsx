// Whom a list of people keeps to, as Slack's 더 보기 over one has it — the
// directory's, and a search's people — : 계정 유형 › (one kind of account),
// 기념 › (new teammates, work anniversaries, each ticked) and 조직 › (the
// people of another organization the reader shares channels with, where there
// is any), each opening beside its row.
import { useEffect, useState, type ReactNode } from "react";

import { callMethod, list } from "./api";
import * as I from "./icons";
import { Submenu, SubmenuRow } from "./Submenu";
import type { User } from "./usePeople";
import type { Words } from "./words";

type Kind = "all" | "deactivated" | "owners" | "admins" | "members" | "guests";
type Mark = "new" | "anniversary";

// Within how many days a start counts as new, and an anniversary as near.
const NEW_DAYS = 30;
const NEAR_DAYS = 7;
const DAY = 86_400_000;

function marked(user: User, mark: Mark, now = new Date()): boolean {
  const start = user.profile?.start_date;
  if (!start) return false;
  const at = new Date(`${start}T00:00`);
  if (mark === "new") return now.getTime() - at.getTime() < NEW_DAYS * DAY && at.getTime() - now.getTime() < NEAR_DAYS * DAY;
  const year = new Date(now.getFullYear(), at.getMonth(), at.getDate());
  return at.getFullYear() < now.getFullYear() && Math.abs(year.getTime() - now.getTime()) < NEAR_DAYS * DAY;
}

function isKind(user: User, kind: Kind): boolean {
  if (kind === "deactivated") return Boolean(user.deleted);
  if (user.deleted) return false;
  const guest = Boolean(user.is_restricted || user.is_ultra_restricted);
  if (kind === "owners") return Boolean(user.is_owner);
  if (kind === "admins") return Boolean(user.is_admin) && !user.is_owner;
  if (kind === "guests") return guest;
  return kind === "all" || (!guest && !user.is_admin);
}

/** The names of the other organizations the people of a list are of. */
function useOrganizations(users: Record<string, User>): [string, string][] {
  const [names, setNames] = useState<Record<string, string>>({});
  const teams = [...new Set(Object.values(users).flatMap((user) => (user.is_external && !user.deleted && user.team_id ? [user.team_id] : [])))];
  useEffect(() => {
    if (teams.length === 0) return;
    void callMethod("team.externalTeams.list").then((answer) =>
      setNames(Object.fromEntries((list<{ team_id: string; team_name: string }>(answer, "organizations") ?? []).map((one) => [one.team_id, one.team_name]))));
  }, [teams.join()]);
  return teams.map((id) => [id, names[id] ?? id]);
}

/** What the reader keeps a list of people to: how many of the three are
 * chosen, whether someone is kept, starting over, and the menu's rows. */
export function usePeopleKinds(t: Words, users: Record<string, User>) {
  const [kind, setKind] = useState<Kind>("all");
  const [marks, setMarks] = useState<Mark[]>([]);
  const [orgs, setOrgs] = useState<string[]>([]);
  const [open, setOpen] = useState<"kind" | "marks" | "orgs" | null>(null);
  const organizations = useOrganizations(users);
  const kinds: [Kind, string][] = [
    ["deactivated", t("kindDeactivated")], ["all", t("kindAll")], ["owners", t("kindOwners")],
    ["admins", t("kindAdmins")], ["members", t("kindMembers")], ["guests", t("kindGuests")],
  ];
  const ticked = <T extends string>(all: T[], one: T) => (all.includes(one) ? all.filter((each) => each !== one) : [...all, one]);
  const tick = (on: boolean, label: string, icon: typeof I.Gift | null, run: () => void) => {
    const Icon = icon;
    return (
      <button key={label} type="button" role="menuitemcheckbox" aria-checked={on} className="m-kind-tick" onClick={run}>
        <span className="m-row-tick">{on && <I.Check size={12} />}</span>
        {Icon && <Icon size={16} />}
        <span>{label}</span>
      </button>
    );
  };
  const row = (which: "kind" | "marks" | "orgs", Icon: typeof I.Gift, label: string, inner: ReactNode) => (
    <SubmenuRow open={open === which} onOpen={() => setOpen(which)} onClose={() => setOpen((now) => (now === which ? null : now))} rowClass="m-kind-row"
      row={<><Icon size={16} /><span>{label}</span><I.CaretRight size={14} /></>}>
      <Submenu className="m-submenu-right">{inner}</Submenu>
    </SubmenuRow>
  );
  return {
    count: (kind === "all" ? 0 : 1) + marks.length + orgs.length,
    // Those who left are looked for only as that kind of account.
    left: kind === "deactivated",
    clear: () => (setKind("all"), setMarks([]), setOrgs([])),
    keeps: (user: User) => isKind(user, kind) && marks.every((mark) => marked(user, mark)) && (orgs.length === 0 || orgs.includes(user.is_external ? (user.team_id ?? "") : "")),
    key: [kind, ...marks, ...orgs].join(),
    rows: (
      <>
        {row("kind", I.Person, t("accountKind"), kinds.map(([value, label]) => (
          <button key={value} type="button" role="menuitemradio" aria-checked={kind === value} onClick={() => setKind(value)}>
            <span className="m-menu-check">{kind === value && <I.Check size={14} />}</span>
            <span>{label}</span>
          </button>
        )))}
        {row("marks", I.Gift, t("celebrations"), (
          <>
            {tick(marks.includes("new"), t("newTeammates"), I.Sparkle, () => setMarks((now) => ticked(now, "new")))}
            {tick(marks.includes("anniversary"), t("workAnniversary"), I.Gift, () => setMarks((now) => ticked(now, "anniversary")))}
          </>
        ))}
        {row("orgs", I.External, t("orgsFilter"), organizations.map(([id, name]) => tick(orgs.includes(id), name, null, () => setOrgs((now) => ticked(now, id)))))}
      </>
    ),
  };
}

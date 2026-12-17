// The people chip, as the original's: a field to search people; the person
// themself, the organization's people and groups, each picking what that person
// owns, or — from the ▸ beside them — what is shared with them, or either;
// then what the whole organization opens, and what someone outside it does —
// to a guest, outside it, what anyone with the link opens in their place, as
// the original's chip of an account of no organization.
// Those picked add up, and one picked again lets go.
import { useEffect, useState } from "react";
import { api, type Group, type Person } from "../api";
import { initials } from "../format";
import { t } from "../i18n";
import { Icon, type IconName } from "../icons";
import { useOrganization } from "../share/GeneralAccess";
import { useDrive } from "../state";
import { ChipPanel, Chip } from "./FilterChips";
import type { Sharer } from "./searchQuery";

/** The names of those the chip showed, by what a search's words hold of them. */
export const names = new Map<string, string>();

/** What a search's words call a person by: their address, or their account where they have none to show. */
export const idOf = (person: Person) => person.emailAddress || person.permissionId;

const same = (one: Sharer["who"], other: Sharer["who"]) => (typeof one === "object" && typeof other === "object" ? one.id === other.id : one === other);

export function PeopleChip({ picked, notMine = false, onPick }: { picked: Sharer[]; notMine?: boolean; onPick: (picked: Sharer[], notMine: boolean) => void }) {
  const { about } = useDrive();
  // The organization by its name, as the share window names it, "Your organization" until its administrators name it.
  const organization = useOrganization();
  const said = ({ who, as }: Sharer): string => {
    if (who === "organization") return organization;
    if (who === "outside") return t("people.outsideShared");
    if (who === "public") return t("people.anyoneWithLink");
    // Who made them, as the search box's suggestion picks them: by name, the person's own too.
    if (as === "creator") return t("people.createdBy", { name: who === "me" ? about.user.displayName : (names.get(who.id) ?? who.id) });
    if (who === "me") return as === "owner" ? t("people.ownedByMe") : as === "shared" ? t("people.sharedWithMe") : t("people.meNamed", { name: about.user.displayName });
    const name = names.get(who.id) ?? who.id;
    return as === "owner" ? t("people.ownedBy", { name }) : as === "shared" ? t("people.sharedWith", { name }) : name;
  };
  const all = [...picked.map(said), ...(notMine ? [t("advanced.notMe")] : [])];
  const chosen = all.length > 1 ? t("people.more", { name: all[0], count: all.length - 1 }) : all[0];
  return (
    <Chip label={t("chip.people")} chosen={chosen} onClear={() => onPick([], false)}>
      {(at, close, keep) => <PeoplePanel at={at} keep={keep} picked={picked} onPick={(next) => (onPick(next, false), close())} onClose={close} />}
    </Chip>
  );
}

function PeoplePanel({ at, keep, picked, onPick, onClose }: {
  at: { x: number; y: number }; keep: string; picked: Sharer[]; onPick: (picked: Sharer[]) => void; onClose: () => void;
}) {
  const { about } = useDrive();
  const organization = useOrganization();
  const [text, setText] = useState("");
  const [{ people, groups }, setFound] = useState<{ people: Person[]; groups: Group[] }>({ people: [], groups: [] });
  // Whose ways there are to pick by are open, beside their line.
  const [open, setOpen] = useState<{ key: string; x: number; y: number } | null>(null);
  useEffect(() => {
    let live = true;
    api.people(text.trim()).then(
      (answer) => {
        if (!live) return;
        const groups = answer.groups ?? [];
        for (const person of answer.people) names.set(idOf(person), person.displayName || person.emailAddress);
        for (const group of groups) names.set(`group:${group.groupId}`, group.displayName);
        setFound({ people: answer.people, groups });
      },
      () => live && setFound({ people: [], groups: [] }),
    );
    return () => {
      live = false;
    };
  }, [text]);
  const me = about.user;
  const wanted = text.trim().toLowerCase();
  const holds = (...said: string[]) => !wanted || said.some((one) => one.toLowerCase().includes(wanted));
  const choose = (who: Sharer["who"], as?: Sharer["as"]) => {
    const now = picked.find((one) => same(one.who, who));
    const rest = picked.filter((one) => one !== now);
    onPick(now && now.as === as ? rest : [...rest, { who, as }]);
  };
  // Those picked stay at the top, found or not, so each can be let go.
  type Row = { who: "me" | { id: string }; name: string; address: string; group?: boolean };
  const rows: Row[] = [
    ...(holds(me.displayName, me.emailAddress) ? [{ who: "me" as const, name: t("people.meNamed", { name: me.displayName }), address: me.emailAddress }] : []),
    ...people.filter((person) => person.permissionId !== me.permissionId).map((person) => ({ who: { id: idOf(person) }, name: person.displayName, address: person.emailAddress })),
    ...groups.map((group) => ({ who: { id: `group:${group.groupId}` }, name: group.displayName, address: t("share.groupOf", { count: group.memberCount ?? 0 }), group: true })),
  ];
  for (const { who } of picked) {
    if (typeof who === "object" && !rows.some((row) => same(row.who, who))) rows.push({ who, name: names.get(who.id) ?? who.id, address: who.id.includes("@") ? who.id : "", group: who.id.startsWith("group:") });
  }
  const chosen = (who: Sharer["who"]) => picked.find((one) => same(one.who, who));
  rows.sort((one, other) => Number(Boolean(chosen(other.who))) - Number(Boolean(chosen(one.who))));
  const roles: [Sharer["as"], string][] = [[undefined, t("people.asAny")], ["owner", t("people.asOwner")], ["shared", t("people.asShared")]];
  const guest = about.leafenOrganization?.outside === true;
  const band = (who: "organization" | "outside" | "public", icon: IconName, name: string, hint?: string) => (
    <button type="button" className="menu-item person-pick" role="menuitemcheckbox" aria-checked={Boolean(chosen(who))} onClick={() => choose(who)} onMouseEnter={() => setOpen(null)}>
      <span className={`person-mark ${who}`}>
        <Icon name={chosen(who) ? "check" : icon} size={16} />
      </span>
      <span className="grow">
        <span className="person-name">{name}</span>
        {hint && <span className="muted">{hint}</span>}
      </span>
    </button>
  );
  return (
    <ChipPanel at={at} keep={keep} label={t("chip.people")} className="people-menu" onClose={onClose}>
      <label className="people-search">
        <Icon name="search" size={20} />
        <input autoFocus placeholder={t("people.search")} aria-label={t("people.search")} value={text} onChange={(event) => setText(event.target.value)} />
      </label>
      <div className="people-rows">
        {rows.map(({ who, name, address, group }) => {
          const now = chosen(who);
          const key = who === "me" ? who : who.id;
          const beside = (row: Element | null) => {
            const box = row?.getBoundingClientRect();
            if (box) setOpen({ key, x: box.right + 192 > window.innerWidth ? box.left - 192 : box.right, y: Math.min(box.top - 8, window.innerHeight - 146) });
          };
          return (
            <div key={key} className={`person-row${now ? " on" : ""}`} onMouseEnter={(event) => beside(event.currentTarget)} onMouseLeave={() => setOpen(null)}>
              <button type="button" className="menu-item person-pick" role="menuitemcheckbox" aria-checked={Boolean(now)} onClick={() => choose(who, now ? now.as : group ? "shared" : "owner")}>
                <span className="person-mark">{now ? <Icon name="check" size={20} /> : group ? <Icon name="group" size={20} /> : <span className="avatar">{initials(name || address)}</span>}</span>
                <span className="grow">
                  <span className="person-name">{name}</span>
                  <span className="muted">{address}</span>
                </span>
              </button>
              <button type="button" className="icon-button small" aria-haspopup="menu" aria-expanded={open?.key === key} aria-label={t("people.roles", { name })} onClick={(event) => beside(event.currentTarget.parentElement)}>
                <Icon name="right" size={18} />
              </button>
              {open?.key === key && (
                <div className="menu person-roles" style={{ left: open.x, top: open.y }} role="menu" aria-label={t("people.roles", { name })}>
                  {(group ? roles.slice(2) : roles).map(([as, label]) => (
                    <button key={label} type="button" className="menu-item" role="menuitemradio" aria-checked={Boolean(now) && now?.as === as} onClick={() => choose(who, as)}>
                      <span className="menu-icon" aria-hidden>{now && now.as === as && <Icon name="check" size={18} />}</span>
                      <span className="menu-label">{label}</span>
                    </button>
                  ))}
                </div>
              )}
            </div>
          );
        })}
      </div>
      {!wanted && (
        <>
          <div className="menu-separator" role="separator" />
          {guest ? (
            band("public", "globe", t("people.anyoneWithLink"))
          ) : (
            <>
              {band("organization", "building", organization)}
              {band("outside", "globe", t("people.outside"), t("people.outsideOf", { name: organization }))}
            </>
          )}
        </>
      )}
    </ChipPanel>
  );
}

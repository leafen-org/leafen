import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { HoverTip } from "@/components/IconTipButton";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { SharePeopleIcon } from "@/icons/leafen";
import type { PropertyAccessRule } from "./propertyAccessApi";
import styles from "./PropertyAccessHoldersTip.module.css";
import { listed } from "@/lib/sentenceGap";

/**
 * The fixed first exception's icon and name, naming in a dark tip over them
 * who has full access to the database, a private one's and a teamspace's
 * alike: the rule's sentence, 6 under it a row each — a person's 18px face, else an
 * 18px group of people in grey — 6 before the name, 12/16.8, rows 4 apart; a
 * person's name in the tip's own white, the others' in its grey. It is 300
 * wide and starts at the icon, 6 over it, while the pointer rests on the icon
 * or the name and not on the rest of the row. Who they are comes with the
 * rule read (database_property_access_holders.go); past those it names, the
 * last row counts the rest.
 */
export function PropertyAccessHoldersTip({ fullAccess, className, children }: {
  fullAccess: PropertyAccessRule["fullAccess"]; className?: string; children: ReactNode;
}) {
  const { t } = useTranslation("propertyAccess");
  const holders = fullAccess?.holders ?? [];
  const label = (
    <>
      <span className={styles.sentence}>{t("fullAccessTip")}</span>
      {holders.map((holder, index) => {
        const person = holder.kind === "person" || holder.kind === "app";
        const name = holder.kind === "workspace" ? t("holderWorkspace") : holder.kind === "teamspace_members" ? t("holderTeamspaceMembers")
          : holder.kind === "teamspace_owners" ? t("holderTeamspaceOwners") : holder.name || t("unknownPerson");
        return (
          <span key={`${holder.kind}:${holder.id ?? ""}:${index}`} className={person ? styles.holder : `${styles.holder} ${styles.group}`}
            data-access-holder={holder.kind}>
            {person ? <PersonAvatar userId={holder.id || null} name={name} size={18} bot={holder.kind === "app"} className={styles.face} />
              : <SharePeopleIcon size="page" weight="fill" aria-hidden="true" className={styles.glyph} />}
            <span className={styles.name}>{name}</span>
          </span>
        );
      })}
      {fullAccess?.more ? <span className={`${styles.holder} ${styles.group}`} data-access-holder="more">
        <span className={styles.name}>{t("holdersMore", { count: fullAccess.more })}</span>
      </span> : null}
    </>
  );
  return <HoverTip label={label} placement="top-start" wide className={className}>{children}</HoverTip>;
}

/**
 * Who keeps the property though the rule narrows it, said under the
 * exceptions while it does: everyone with full access to the database other
 * than the reader — a teamspace's members, the workspace, a group, someone
 * shared with — sees and edits it, as the fixed first exception's tip says
 * on hover (Leafen's own line: 2026-12-02, two people hid a margin column
 * from a teamspace whose members all had full access, and it stayed in
 * view). Named as the tip names them, three at most and how many more.
 */
export function FullAccessStaysNote({ rule, viewerId }: { rule: Pick<PropertyAccessRule, "defaultLevel" | "fullAccess"> | null; viewerId: string }) {
  const { t } = useTranslation("propertyAccess");
  if (!rule || rule.defaultLevel === "inherit" || rule.defaultLevel === "edit") return null;
  const others = (rule.fullAccess?.holders ?? []).filter(holder => !(holder.kind === "person" && holder.id === viewerId));
  if (!others.length) return null;
  const names = others.slice(0, 3).map(holder => holder.kind === "workspace" ? t("holderWorkspace") : holder.kind === "teamspace_members"
    ? t("holderTeamspaceMembers") : holder.kind === "teamspace_owners" ? t("holderTeamspaceOwners") : holder.name || t("unknownPerson"));
  const more = others.length - names.length + (rule.fullAccess?.more ?? 0);
  const who = more ? t("holdersNamedMore", { names: listed(names), count: more }) : listed(names);
  return <p className={styles.stays} role="note" data-access-full-stays>{t("fullAccessStays", { who })}</p>;
}

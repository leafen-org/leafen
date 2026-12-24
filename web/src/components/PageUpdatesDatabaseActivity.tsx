import { titleWithClosedMentions } from "@/lib/closedMentions";
import type { MouseEvent, ReactElement, ReactNode } from "react";
import { Trans, useTranslation } from "react-i18next";
import { i18next } from "@/i18n";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import type { GraphValueType } from "@/contentGraphWire.generated";
import { pageHref } from "@/lib/navigation";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import type { PageHistoryActorProfile } from "@/pageHistoryWire.generated";
import type { WorkspaceActivityRecord } from "@/workspaceActivityWire.generated";
import type { Session } from "@/types";
import { PropertyTypeIcon } from "./database/PropertyTypeIcon";
import { ActivityViewIcon } from "./updates/ActivityViewIcon";
import { untitledActivityName } from "./updates/activityNames";
import { koreanActorSubject } from "@/lib/koreanParticles";

import styles from "./PageAnalyticsPanel.module.css";
import { listed } from "@/lib/sentenceGap";

// What each change is called: a renamed row, view or property is edited, as
// the updates say of a row's new name.
const didOf: Record<string, string> = {
  create: "create", edit: "edit", rename: "edit", delete: "delete", restore: "restore", move: "move",
};
const entities = new Set(["page", "view", "property", "dataSource"]);

/** What was done to a database's own thing, in the workspace's updates' words: a sentence for each thing and what was done to it. */
function DatabaseActivitySentence({ did, self, name, values, actor, target, db }: {
  did: string; self: boolean; name: string; values: { title: string; database: string }; actor: ReactElement; target: ReactElement; db: ReactElement;
}) {
  const { t } = useTranslation(["pageAnalytics", "updatesPanel"]);
  return <Trans t={t} i18nKey={`updatesPanel:inbox.activity.did.${did}`} context={self ? "self" : undefined} values={{ name, ...values }}
    components={{ actor, target, db }} />;
}

/** Who did it, the reader in the line's weight, and Korean's ending after them. */
function ActivityWho({ bold, subject, children }: { bold: boolean; subject: string; children?: ReactNode }) {
  return <>{bold ? <strong className={styles.updateWho}>{children}</strong> : children}{subject}</>;
}

/** A named thing of an update's, its type's or layout's mark before it. */
function ActivityNamed({ icon, href, onClick, children }: { icon: ReactNode; href: string; onClick(event: MouseEvent<HTMLAnchorElement>): void; children?: ReactNode }) {
  return <>{icon}{icon ? " " : null}<a href={href} className={styles.updatePageLink} onClick={onClick}>{children}</a></>;
}

/**
 * One of a database's own updates, as the updates tab for an inline
 * database opened alone says it: a row made (with a stop),
 * a view made in the database by someone (no stop), a property made (with a
 * stop) and the database itself made, as a "컬렉션" (with a stop), after who
 * did it, as a page's updates name them; a row's edit shows its title under
 * it. A row's update
 * sits under the database, a view's under its page, and a property's or the
 * database's own has no place (`place`).
 */
export function databaseActivityHead({ item, database, databaseHref, titleLabel, profiles, session, onFollow, t }: {
  item: WorkspaceActivityRecord;
  database: string;
  databaseHref: string;
  titleLabel?: string;
  profiles: ReadonlyMap<string, PageHistoryActorProfile>;
  session: Session;
  onFollow(event: MouseEvent<HTMLAnchorElement>): void;
  t: ReturnType<typeof useTranslation<"pageAnalytics">>["t"];
}) {
  const self = item.actorId === session.user.id;
  // An integration's change is named by it alone, as a page's are, and an
  // app's own account's by its name alone as a connection is (no "님").
  const app = !self && profiles.get(item.actorId)?.app === true;
  const integration = item.integrationsOnly ? listed(item.integrations ?? []) : "";
  const name = integration || (self ? i18next.t("updatesPanel:inbox.activity.self") : profiles.get(item.actorId)?.displayName || t("updates.someone"));
  const alone = Boolean(integration) || app;
  const subject = koreanActorSubject(alone ? "service" : self ? "reader" : profiles.get(item.actorId)?.displayName ? "person" : "unnamed");
  const entity = entities.has(item.entityType) ? item.entityType : "page";
  // An unnamed view is called its layout, a property its type (activityNames.ts).
  const title = titleWithClosedMentions(item.name).trim() || untitledActivityName(entity, item.kind);
  // A row opens as its page; a view, a property or the database itself, the database.
  const href = entity === "page" ? pageHref(item.entityId) : databaseHref;
  const icon = entity === "view" ? <ActivityViewIcon kind={item.kind} size="small" />
    : entity === "property" && item.kind ? <PropertyTypeIcon type={item.kind as GraphValueType} /> : <span />;
  const edited = entity === "page" && (item.action === "edit" || item.action === "rename");
  return {
    place: entity === "page" ? "database" as const : entity === "view" ? "page" as const : null,
    avatar: (
      <PersonAvatar className={styles.updateAvatar} name={integration || profiles.get(item.actorId)?.displayName || name} size={24} bot={alone}
        userId={integration ? null : item.actorId} />
    ),
    summary: (
      <p className={styles.updateSummary}>
        <DatabaseActivitySentence did={`${entity}.${didOf[item.action] ?? "edit"}`} self={self && !alone}
          values={{ title, database: database.trim() || untitledPageDisplayTitle({ kind: "database" }) }}
          name={name} actor={<ActivityWho bold={!self} subject={i18next.language.startsWith("ko") ? subject : ""} />}
          target={<ActivityNamed icon={entity === "page" ? null : icon} href={href} onClick={onFollow} />}
          db={<a href={databaseHref} className={styles.updatePageLink} onClick={onFollow} />} />
      </p>
    ),
    // A row's edit shows its title under it ("Aa Name / row two").
    value: edited ? (
      <div className={styles.updateChanges}>
        <div className={styles.updateTitle}>
          <span className={styles.updateTitleLabel}><PropertyTypeIcon type="title" /><span>{titleLabel?.trim() || t("updates.titleLabel")}</span></span>
          <a href={href} onClick={onFollow}><span data-added>{title}</span></a>
        </div>
      </div>
    ) : null,
  };
}

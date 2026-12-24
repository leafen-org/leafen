import { Fragment, useState } from "react";
import { useTranslation } from "react-i18next";

import { PersonAvatar } from "@/components/people/PersonAvatar";
import { importedPeopleFailureMessage, type ImportedPeopleMappingService } from "@/lib/importedPeopleMappingView";
import { tellPeopleRuleWaits, type LeftPersonPages, type LeftPersonPagesAction, type PeopleRuleWaits } from "@/lib/peopleRuleWaits";

import chromeStyles from "./WorkspaceSettingsChrome.module.css";
import memberStyles from "./WorkspaceSettingsMembers.module.css";
import responsiveStyles from "./WorkspaceSettingsResponsive.module.css";
import styles from "./ImportedPeopleWaits.module.css";

const WAYS = { removed: "leftWayRemoved", left: "leftWayLeft", demoted: "leftWayDemoted", moved: null, rows: null, "": "leftWayUnknown" } as const;
const GROUPS = {
  left: { title: "leftTitle", body: "leftBody", open: "leftOpen" },
  moved: { title: "movedTitle", body: "movedBody", open: "movedOpen" },
  rows: { title: "rowsTitle", body: "rowsBody", open: "leftOpen" },
} as const;

/**
 * People who left the workspace with pages open to them by its databases'
 * page rules, as an update found them: closed to whoever was taken out or
 * left, still open where it couldn't tell or they were made a guest. The
 * owner opens them again just as they were, closes them, or leaves them so,
 * and can choose otherwise later. Under them, by themselves, stand people a
 * rule names on pages that weren't open to them where the workspace moved
 * from either, for its owner had yet to choose; and then people in the
 * workspace with pages open that went to another database, by the rules of
 * the one they left: closed, a page follows the rules of the database it is
 * in, and kept, it is shared with them by hand.
 */
export function LeftPeoplePages({ left, onChange, part, service, workspaceId }: {
  left: readonly LeftPersonPages[];
  onChange: (waits: PeopleRuleWaits) => void;
  /** The settings part this section answers for, when no other does. */
  part?: string;
  service: ImportedPeopleMappingService;
  workspaceId: string;
}) {
  const { t } = useTranslation(["importedPeopleMapping"]);
  const [busy, setBusy] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");

  const take = (next: PeopleRuleWaits) => {
    onChange(next);
    tellPeopleRuleWaits(workspaceId, next);
  };
  const choose = async (person: LeftPersonPages, action: LeftPersonPagesAction) => {
    setBusy(person.userId);
    setNotice("");
    setError("");
    try {
      take(await service.chooseLeft(workspaceId, person, action));
      const done = person.way === "rows" ? action === "keep" ? "rowsKept" : "rowsClosed" : action === "keep" ? "" : action === "open" ? "leftOpened" : "leftClosed";
      if (done) setNotice(t(done, { count: person.pages, name: person.name || person.email }));
    } catch (caught) {
      // The pages are more or fewer than the owner was shown: they see the count now and choose again.
      const changed = caught instanceof Error && "status" in caught && caught.status === 409;
      setError(changed ? t("leftChanged") : importedPeopleFailureMessage(caught, "apply"));
      if (changed) await service.listWaits(workspaceId).then(take, () => undefined);
    } finally {
      setBusy("");
    }
  };

  if (!left.length && !notice && !error) return null;
  const groupOf = ({ way }: LeftPersonPages) => way === "moved" || way === "rows" ? way : "left";
  const groups = (["left", "moved", "rows"] as const).map((key) => [key, left.filter((person) => groupOf(person) === key)] as const)
    .filter(([, people]) => people.length);
  return (
    <div className={responsiveStyles.subsection} data-left-people-pages data-settings-part={part}>
      {error ? <div className={chromeStyles.notice} role="alert">{error}</div> : null}
      {notice ? <div className={chromeStyles.notice} data-tone="neutral" role="status">{notice}</div> : null}
      {groups.map(([group, people]) => (
        <Fragment key={group}>
          <div className={chromeStyles.sectionHeader}>
            <div>
              <div className={responsiveStyles.subsectionTitle}>{t(GROUPS[group].title)}</div>
              <div className={chromeStyles.organizationMeta}>{t(GROUPS[group].body)}</div>
            </div>
          </div>
          <div className={memberStyles.memberList}>
            {people.map((person) => {
              const name = person.name || person.email, way = WAYS[person.way];
              return (
                <div key={person.userId} className={memberStyles.memberRow}>
                  <PersonAvatar className={memberStyles.memberAvatar} name={name} avatar={person.avatar} size={34} />
                  <span className={memberStyles.memberText}>
                    <strong>{name}</strong>
                    <span className={styles.words}>
                      {way ? <>{t(way)}{" · "}</> : null}
                      {t(person.closed ? "leftPagesClosed" : "leftPagesOpen", { count: person.pages })}
                    </span>
                  </span>
                  <span className={memberStyles.memberControls}>
                    {person.chosen ? null : <button type="button" className={chromeStyles.secondaryButton} disabled={Boolean(busy)}
                      onClick={() => void choose(person, "keep")}>{t("waitKeep")}</button>}
                    <button type="button" className={chromeStyles.secondaryButton} disabled={Boolean(busy)} aria-busy={busy === person.userId || undefined}
                      aria-label={t(person.closed ? "leftOpenAria" : "leftCloseAria", { name })}
                      onClick={() => void choose(person, person.closed ? "open" : "close")}>
                      {t(person.closed ? GROUPS[group].open : "leftClose")}</button>
                  </span>
                </div>
              );
            })}
          </div>
        </Fragment>
      ))}
    </div>
  );
}

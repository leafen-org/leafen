import { useTranslation } from "react-i18next";
import { HoverTip } from "@/components/IconTipButton";
import type { WorkspacePermissionGroup } from "@/workspaceMembershipApi";
import tags from "@/components/people/NameTag.module.css";
import styles from "./WorkspaceGroupNameMarks.module.css";
import { ownWords } from "@/lib/textDirection";

/**
 * The marks after a group's name in the list:
 * "그룹 소유자" in purple where the reader owns the group, or "그룹 멤버" in
 * blue where they are only in it, then "제한됨" in yellow where it holds a
 * restricted member, with its tip above it; a group with none of them has
 * none. The server says which (its list's owners, readerMember and
 * hasRestrictedMember). A phone's line takes its members' line's tag shape.
 */
export function WorkspaceGroupNameMarks({ group, readerId, phone = false }: { group: WorkspacePermissionGroup; readerId: string; phone?: boolean }) {
  const { t } = useTranslation(["workspaceSettingsDialog", "peopleProfiles"]);
  const tag = phone ? `${tags.tag} ${tags.phone}` : tags.tag;
  return (
    <>
      {group.owners?.includes(readerId) ? (
        <span className={`${tag} ${tags.purple}`} data-group-reader-owner>{t("groupOwnerTag")}</span>
      ) : group.readerMember ? (
        <span className={`${tag} ${tags.blue}`} data-group-reader-member>{t("groupReaderMemberTag")}</span>
      ) : null}
      {group.hasRestrictedMember ? (
        <HoverTip label={t("groupRestrictedMemberTip")} placement="top" wide className={`${tag} ${tags.yellow}`}>
          {t("peopleProfiles:restricted")}
        </HoverTip>
      ) : null}
    </>
  );
}

/** A group's name with its marks after it, 8px apart, the name giving way first. */
export function WorkspaceGroupNameLine({ group, readerId, nameClass }: { group: WorkspacePermissionGroup; readerId: string; nameClass: string }) {
  return (
    <span className={styles.line}>
      <span className={nameClass} {...ownWords()}>{group.name}</span>
      <WorkspaceGroupNameMarks group={group} readerId={readerId} />
    </span>
  );
}

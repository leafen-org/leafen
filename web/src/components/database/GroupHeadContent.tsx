import { useTranslation } from "react-i18next";
import { CaretRightFill, DotsHorizontal, Plus } from "../icons";
import { chipStyle } from "./colors";
import { GroupPageGlyph, type GroupPage } from "./GroupPageGlyph";
import { groupPageId, GroupPageName } from "./GroupPageName";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { statusGroupTitle } from "./StatusGroupLabel";
import { cappedCount } from "@/lib/countCap";
import styles from "./databaseSheet";
import { ownWords } from "@/lib/textDirection";

export type GroupHeadGroup = {
  key: string; label?: string; color?: string; checkbox?: boolean; page?: GroupPage; sprintPlace?: string;
  statusStage?: Parameters<typeof statusGroupTitle>[0]["statusStage"]; statusOption?: boolean;
  /** A person's group: their avatar before their name. */
  person?: string;
};

/**
 * A group's head, a table's and a list's alike: its filled triangle, turned down while open; its name
 * — an option's chip, a status's mark, a checkbox's box, a related page's glyph — then its count where
 * the view shows counts (over 99 "99+", cappedCount), its "⋯" and "+", shown on a desktop while the
 * head is pointed at. Its chip, where the view has a menu for it, is pressed to rename its option in
 * place (`onMenu` with `naming`, ViewGroupOptions' GroupRename), list and gallery do: the chip in a
 * press area 3px around it, where it stood;
 * a person's, their avatar and name, gives the group another person
 * (GroupPersonPicker); a relation's, its page's icon and name, opens that page
 * (GroupPageName), for whoever reads it too.
 */
export function GroupHeadContent({ group, collapsed, count, onToggle, onMenu, onAdd }: {
  group: GroupHeadGroup; collapsed: boolean;
  /** How many pages it holds, where the view shows counts. */
  count?: number;
  onToggle(): void; onMenu?(element: HTMLElement, naming?: boolean): void; onAdd?(): void;
}) {
  const { t } = useTranslation(["boardView", "pageTreeItem", "propValue", "databaseView"]);
  const groupName = group.label ?? (group.key === "__no_group__" ? t("boardView:none") : group.key);
  // Both checkbox groups are named for the property; the box tells them apart.
  const groupLabel = group.checkbox === undefined ? groupName
    : `${groupName} ${t(group.checkbox ? "propValue:checkbox.checked" : "propValue:checkbox.unchecked")}`;
  // A person's chip, their avatar and name, gives the group another person (ViewGroupOptions' GroupPersonPicker).
  const personChip = Boolean(onMenu && group.person && group.key.startsWith("person:"));
  const pageId = groupPageId(group);
  const avatar = group.person ? <PersonAvatar className={`${styles.personAvatar} ${styles.tableGroupPerson}`} userId={group.person} name={groupName} size={20} /> : null;
  return (
    <>
      <button type="button" className={styles.tableGroupToggle} aria-expanded={!collapsed}
        aria-label={t(collapsed ? "pageTreeItem:expand" : "pageTreeItem:collapse", { title: groupLabel })} onClick={onToggle}>
        {/* A caret by the group's 14px name: 11.2px, turned down while open. */}
        <CaretRightFill aria-hidden="true" />
      </button>
      {/* A checkbox group's box is an unnamed, disabled checkbox holding the group's state, the property's
          name beside it, in table and board group heads alike. */}
      {group.checkbox !== undefined ? (
        <span className={styles.cardCheckbox} data-checked={group.checkbox ? "true" : undefined} data-table-group-checkbox
          role="checkbox" aria-checked={group.checkbox} aria-disabled="true">
        </span>
      ) : null}
      {group.sprintPlace ? (
        // "현재:" before the current sprint.
        <span className={styles.tableGroupPlace} data-table-group-sprint={group.sprintPlace} data-before-page={pageId ? "" : undefined}>
          {t("databaseView:sprintGroupPlace", { place: t(`databaseView:relativeSprints.${group.sprintPlace}`) })}
        </span>
      ) : null}
      {pageId ? <GroupPageName pageId={pageId} page={group.page} name={groupName} className={styles.tableGroupPageName} />
        : <GroupPageGlyph page={group.page} pixels={16} data-table-group-page />}
      {group.person && !personChip ? avatar : null}
      {onMenu && (personChip || !group.statusStage && (group.statusOption || group.color)) ? (
        <button type="button" className={styles.tableGroupNameButton} data-table-group-name onClick={(event) => onMenu(event.currentTarget, true)}>
          {personChip ? avatar : null}{groupNameChip(group, groupName)}</button>
      ) : pageId ? null : groupNameChip(group, groupName)}
      <span className={styles.tableGroupTail} data-after-chip={group.color ? "true" : undefined}>
        {count !== undefined ? <span className={styles.tableGroupCount} data-table-group-count>{cappedCount(count)}</span> : null}
        {onMenu ? (
          <button type="button" className={styles.tableGroupAction} aria-label={t("boardView:groupActions", { groupName: groupLabel })} aria-haspopup="menu"
            onClick={(event) => onMenu(event.currentTarget)} data-table-group-menu><DotsHorizontal size="small" aria-hidden="true" /></button>
        ) : null}
        {onAdd ? (
          <button type="button" className={styles.tableGroupAction} aria-label={t("boardView:addToGroup", { groupName: groupLabel })}
            onClick={onAdd} data-table-group-add data-types-next=""><Plus size="small" aria-hidden="true" /></button>
        ) : null}
      </span>
    </>
  );
}

/** A group's name as its head shows it: a status's mark or option, an option's chip, or its words. */
function groupNameChip(group: GroupHeadGroup, groupName: string) {
  return statusGroupTitle(group, groupName) ?? <span className={styles.tableGroupLabel} data-table-group-chip={group.color ? "true" : undefined}
    style={group.color ? chipStyle(group.color) : undefined} {...ownWords()}>{groupName}</span>;
}

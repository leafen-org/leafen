import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { PersonGroupMenu } from "./PersonGroupMenu";
import type { PropertyCellEnvironment } from "./propertyCellTypes";

/** The person a group's chip stands for — a board's column of a person, a table's, list's, gallery's or timeline's `person:` group — or null for the group of no one. */
export function chipPerson(property: { type: string } | null | undefined, key: string): string | null {
  if (property?.type !== "person" || !key || key.startsWith("__") || key.startsWith("unknown:")) return null;
  return key.startsWith("person:") ? key.slice("person:".length) || null : key;
}

/**
 * A person's group given another person from its name chip: the chip opens
 * the workspace's people (PersonGroupMenu) 4px under its press area, its
 * left on the area's, the search taking the caret, Enter picking the line
 * marked; the person picked goes to every page of the group in its person's
 * place (personGroupGiven, `onGive`) and the window closes; one with a
 * group already says "그룹이 이미 존재합니다.", the list staying open; the group's
 * own person closes it with nothing changed. The group of no one opens
 * nothing (chipPerson). Escape closes it, the focus back on the chip, as
 * "+ 신규 그룹"'s (useGroupAddPicker).
 */
export function GroupPersonPicker({ environment, personId, returnTo, has, onGive, onClose }: {
  environment: PropertyCellEnvironment;
  /** The group's person. */
  personId: string;
  /** The chip, under which it opens and to which the focus goes back. */
  returnTo: HTMLElement;
  /** Whether a person has a group in the view already. */
  has(personId: string): boolean;
  onGive(personId: string): void;
  onClose(): void;
}) {
  const { t } = useTranslation("boardView");
  const triggerRef = useRef<HTMLElement | null>(returnTo);
  return (
    <PersonGroupMenu environment={environment} triggerRef={triggerRef} gap={4} ariaLabel={t("renameGroup")}
      has={(id) => id !== personId && has(id)} onClose={onClose}
      onPick={(id) => { onClose(); if (id !== personId) onGive(id); }} />
  );
}

import { i18next } from "@/i18n";
import { confirmAction, confirmChoice } from "@/components/ConfirmActionDialog";
import { Trash } from "@/icons/leafen";
import { verificationPartner } from "@/lib/databaseDeletedProperties";
import { chooseRelatedPropertyDeletion } from "@/lib/relatedPropertyDeletion";
import { inlineDatabasePlaceholderTitle } from "../editor/databaseTitles";

type DeletedProperty = {
  id: string;
  type: string;
  /** The database it belongs to. */
  dataSourceId: string;
  config?: Record<string, unknown> | null;
};

/**
 * Asks before a property goes to the database's deleted properties. A
 * two-way relation to another database asks what happens to its other side:
 * "관련 속성도 함께 삭제", chosen first, or "이 속성만 삭제", which ends the two-way sync
 * — each a card naming that database, under a bin, "삭제하기" in solid red.
 * True once the person confirms; the choice goes with the deletion
 * (lib/relatedPropertyDeletion.ts). A Verification or the Owner it names, a
 * wiki's too, says the other goes with it and asks once for both, in words
 * of our own, in the narrower card of a plain question.
 */
export async function confirmPropertyDeletion({ property, database, relatedDatabase, properties = [] }: {
  property: DeletedProperty;
  /** The database's own name. */
  database: string;
  /** The name of the database a relation points to, as the reader sees it. */
  relatedDatabase?: (dataSourceId: string) => string | undefined;
  /** The database's properties, where the other of a Verification's pair is found by its mark. */
  properties?: readonly { id: string; name: string; verificationPair?: string }[];
}): Promise<boolean> {
  const t = i18next.t.bind(i18next);
  const target = typeof property.config?.relationDatabaseId === "string" ? property.config.relationDatabaseId : "";
  const twoWay = property.type === "relation" && typeof property.config?.relatedPropertyId === "string"
    && Boolean(property.config.relatedPropertyId) && Boolean(target) && target !== property.dataSourceId;
  const partner = verificationPartner(properties, property.id);
  if (partner) {
    return confirmAction({ message: t("tableView:deleteVerificationPairConfirm", { database, other: partner.name }),
      confirmLabel: t("tableView:deleteVerificationPairAction"), danger: true });
  }
  const message = t("tableView:deletePropertyConfirm", { database });
  if (!twoWay) {
    return confirmAction({ message, confirmLabel: t("common:actions.delete"), danger: true, roomy: true });
  }
  const other = relatedDatabase?.(target)?.trim() || inlineDatabasePlaceholderTitle();
  const choice = await confirmChoice({
    message, emphasis: database, icon: <Trash size="card" aria-hidden="true" />, dangerChoices: true,
    confirmLabel: t("tableView:deleteRelatedPropertyConfirm"), danger: "filled",
    choices: [
      { value: "delete", label: t("tableView:deleteRelatedPropertyBoth"), description: t("tableView:deleteRelatedPropertyBothDetail", { database: other }) },
      { value: "keep", label: t("tableView:deleteRelatedPropertyOnly"), description: t("tableView:deleteRelatedPropertyOnlyDetail", { database: other }) },
    ],
  });
  if (choice !== "delete" && choice !== "keep") return false;
  chooseRelatedPropertyDeletion(property.id, choice);
  return true;
}

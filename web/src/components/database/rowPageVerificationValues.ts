import type { GraphProperty } from "@/contentGraph";
import type { PageVerificationValues } from "../page/pageVerificationWrite";
import { galleryPresentationProperty } from "./galleryViewModel";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import { unverifiedPropertyValue, verifiedPropertyValue } from "./structuredPropertyValues";

/**
 * The Owner a page's Verification property goes with: the one it names, as a
 * database given a Verification property names its own, or, on a wiki's
 * page, the wiki's Owner, the one person among the properties under its
 * title (database_row_page_wiki.go puts the wiki's Owner, Verification and
 * Tags there).
 */
export function verificationOwnerProperty(
  properties: readonly GraphProperty[], verification: GraphProperty | undefined, wikiBar?: readonly string[],
): GraphProperty | undefined {
  if (!verification) return undefined;
  const named = (verification.config as { ownerPropertyId?: unknown } | undefined)?.ownerPropertyId;
  if (typeof named === "string" && named) return properties.find((property) => property.id === named);
  return wikiBar ? properties.find((property) => property.type === "person" && wikiBar.includes(property.id)) : undefined;
}

/**
 * A page its database's Verification property verifies — a wiki's page, or
 * another database's page once it has one — changes from its "인증됨" menu as
 * that value does: "만료일" verifies it again from now until the end picked,
 * its cell reading "…까지 인증 유효"; "소유자" adds and takes away its Owner's
 * people; "인증 정보 제거" leaves the value empty, its owners kept. Each is the
 * cell's own write (its environment's setValue), so the cells under the
 * title and the badge show it at once and the server holds it to the rules
 * its cell's value follows — who may verify a wiki's page, an owner named
 * for a page verified without one. Without a place to write its values — a
 * page locked, or one read only — none.
 */
export function rowPageVerificationValues(
  environment: PropertyCellEnvironment | undefined, rowId: string, properties: readonly GraphProperty[],
  verifiedWith: GraphProperty | undefined, wikiBar?: readonly string[],
): PageVerificationValues | undefined {
  if (!environment || !verifiedWith) return undefined;
  const { operations, context, snapshot } = environment;
  // As its cells name them to their writes.
  const cellProperty = (property: GraphProperty) => galleryPresentationProperty(property, properties.indexOf(property));
  const verification = cellProperty(verifiedWith);
  const ownedBy = verificationOwnerProperty(properties, verifiedWith, wikiBar);
  const owner = ownedBy ? cellProperty(ownedBy) : undefined;
  return {
    verify: (expiresAt) => void operations.setValue(rowId, verification, verifiedPropertyValue(expiresAt ?? null, snapshot.userId), context),
    unverify: () => void operations.setValue(rowId, verification, unverifiedPropertyValue(), context),
    setOwners: owner ? (owners) => Promise.resolve(operations.setValue(rowId, owner, owners.length ? owners : null, context))
      .then(() => true, () => false) : undefined,
  };
}

/**
 * The order a view lists its properties in, whatever its layout: its table's
 * columns, its cards' and list's lines, its "속성 표시 여부" and "속성"
 * panels. A view keeps no order until one is set through it, and
 * shows its title first and the rest by name meanwhile; once set (a column
 * added from its head, inserted, moved, resized, wrapped or hidden, a
 * property shown from its panel, one made from its settings' "새 속성"), the
 * listed ones keep their places and those made since elsewhere — another
 * view, a page, the API — follow them by name. The view a property is made
 * from lists it last (viewPropertyMade.ts, tableConfigAfterAdd).
 */

/**
 * Two property names in order: compared by their UTF-16 code units,
 * case and accents as they are — "10" < "2a" < "9" < "Banana" < "_x" <
 * "apple" < "zed" < "Éclair" < "ㄱ자음" < "漢字" < "가" < "𝐀" < "😀" < "Ａ".
 */
export function comparePropertyNames(left: string, right: string) {
  return left < right ? -1 : left > right ? 1 : 0;
}

type ViewPropertyLike = { id: string; name: string; type: string; config?: unknown };

/**
 * The properties in a view's order: the ones `order` lists first, as listed,
 * then the rest by name with the title ahead of them, an Owner made with a
 * Verification right after it unless `order` lists it
 * (ownersAfterVerifications). Properties of the same name keep the order
 * they came in.
 */
export function orderViewProperties<Property extends ViewPropertyLike>(
  properties: readonly Property[],
  order?: readonly string[],
): Property[] {
  const byId = new Map(properties.map((property) => [property.id, property]));
  const listed = [...new Set(order ?? [])].flatMap((id) => byId.get(id) ? [byId.get(id)!] : []);
  const seen = new Set(listed.map((property) => property.id));
  const rest = properties.filter((property) => !seen.has(property.id)).sort((left, right) => (
    Number(right.type === "title") - Number(left.type === "title") || comparePropertyNames(left.name, right.name)
  ));
  return ownersAfterVerifications([...listed, ...rest], seen);
}

/**
 * Each Owner made with a Verification — the one the Verification names
 * (ownerPropertyId) — right after it, where its name would put it before it
 * ("Owner" before "Verification", or before "인증"), so a new Verification's
 * Owner shows at its right in every view, unless the view's
 * order lists the Owner somewhere of its own. A wiki's own pair, made Owner
 * first, names none and keeps its order. The server's views follow the same
 * rule (database_view_property_order.go).
 */
function ownersAfterVerifications<Property extends ViewPropertyLike>(ordered: Property[], listed: ReadonlySet<string>): Property[] {
  const present = new Map(ordered.map((property) => [property.id, property]));
  const following = new Map<string, Property>();
  for (const property of ordered) {
    const owner = property.type === "verification" ? (property.config as { ownerPropertyId?: unknown } | undefined)?.ownerPropertyId : undefined;
    if (typeof owner === "string" && owner !== property.id && !listed.has(owner) && present.has(owner)) following.set(owner, present.get(owner)!);
  }
  if (!following.size) return ordered;
  return ordered.flatMap((property) => {
    if (following.has(property.id)) return [];
    const owner = property.type === "verification" ? (property.config as { ownerPropertyId?: unknown } | undefined)?.ownerPropertyId : undefined;
    return typeof owner === "string" && following.has(owner) ? [property, following.get(owner)!] : [property];
  });
}

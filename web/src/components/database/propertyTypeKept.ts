import { sprintManagedProperty } from "./databaseSprintContext";

/**
 * Whether a property keeps its type wherever its menus and settings show it, its "유형"
 * faded with a lock and no "유형 변경" (the server refuses the change too,
 * refuseKeptPropertyType): one its sprints manage while they are on, and either of a data
 * source's Verification and the Owner it names, as the server marks each with the other.
 * A task database's own properties keep theirs by its roles
 * (DatabaseTaskRolePropertiesContext).
 */
export function propertyTypeKept(property: { sprintManaged?: string; verificationPair?: string }) {
  return sprintManagedProperty(property) || Boolean(property.verificationPair);
}

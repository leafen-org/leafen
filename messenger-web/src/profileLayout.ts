// A profile's layout as the profile configuration has it: its sections in their
// order, a field's section by its ID, the organization's standard fields by the
// names the screens give them, and the words a field's kind goes by — what the
// profile pane and the admin page both read.
import type { TeamProfileField } from "./teamWire.generated";
import type { Word, Words } from "./words";

/** A field as the screens hold it: what every one has, and what the
 * server gives one it keeps (a new one has none of it yet). */
export type Field = Pick<TeamProfileField, "id" | "label" | "hint" | "type" | "possible_values" | "is_hidden">
  & Partial<Pick<TeamProfileField, "section_id" | "source" | "scim_attribute" | "standard" | "is_searchable">>;
export type Section = "header" | "contact" | "people" | "org" | "about" | "other";

export const SECTIONS: [Section, Word][] = [
  ["header", "profileHeader"], ["contact", "contactInfo"], ["people", "profilePeople"], ["org", "profileOrg"], ["about", "aboutMe"], ["other", "profileOther"],
];

export const sectionID = (section: Section) => ({ header: "XsHEADER", contact: "XsCONTACT", people: "XsPEOPLE", org: "XsORG", about: "XsABOUTME", other: "XsOTHER" })[section];

// The organization's standard fields by the names the screens give them.
const STANDARD: Record<string, Word> = {
  city: "fieldCity", state: "fieldState", country: "fieldCountry", manager: "fieldManager", organization: "fieldOrganization",
  department: "fieldDepartment", division: "fieldDivision", cost_center: "fieldCostCenter", employee_id: "fieldEmployeeId",
};

/** A field's name: its own, or a standard one's as the screens name it. */
export const fieldName = (t: Words, field: Pick<Field, "label" | "standard">) => field.label || (field.standard && STANDARD[field.standard] ? t(STANDARD[field.standard]!) : "");

/** A field's kind, as the configuration says it. */
export const kindWord = (field: Pick<Field, "type">): Word =>
  ({ link: "kindLink", date: "fieldDate", user: "kindPerson", long_text: "fieldLong" } as Record<string, Word>)[field.type] ?? "kindText";

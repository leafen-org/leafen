package store

// stepProfileLayout gives each profile field the section it shows in (as
// Slack's profile configuration has them: header, contact, people, org —
// Slack's "소속" —, about and other), where its value comes from — the
// person ("user"), the Web API ("api"), or the company's directory over
// SCIM ("scim", its attribute in directory_attribute) —, whether search
// finds people by it, and, for the fields every organization starts with,
// which standard one it is (its label "" while it is named as the screens
// name it). Every organization has the standard ones, off until turned on:
// the city, state and country (the API's), and what the directory sends —
// the manager, the organization, department, division and cost center, and
// the employee ID.
var stepProfileLayout = `
ALTER TABLE profile_fields ADD COLUMN section TEXT NOT NULL DEFAULT 'about' CHECK (section IN ('header', 'contact', 'people', 'org', 'about', 'other'));
ALTER TABLE profile_fields ADD COLUMN source TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('user', 'api', 'scim'));
ALTER TABLE profile_fields ADD COLUMN searchable INTEGER NOT NULL DEFAULT 0;
ALTER TABLE profile_fields ADD COLUMN standard TEXT NOT NULL DEFAULT '';
CREATE TABLE profile_standard (
	name TEXT PRIMARY KEY,
	type TEXT NOT NULL,
	section TEXT NOT NULL,
	source TEXT NOT NULL,
	attribute TEXT,
	position INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
INSERT INTO profile_standard (name, type, section, source, attribute, position) VALUES
	('city', 'text', 'header', 'api', NULL, 1), ('state', 'text', 'header', 'api', NULL, 2), ('country', 'text', 'header', 'api', NULL, 3),
	('manager', 'user', 'people', 'scim', 'manager', 4), ('organization', 'text', 'org', 'scim', 'organization', 5),
	('department', 'text', 'org', 'scim', 'department', 6), ('division', 'text', 'org', 'scim', 'division', 7),
	('cost_center', 'text', 'org', 'scim', 'costCenter', 8), ('employee_id', 'text', 'other', 'scim', 'employeeNumber', 9);
INSERT INTO profile_fields (id, org, label, hint, type, options, position, hidden, directory_attribute, created_at, section, source, standard)
	SELECT 'Xf' || upper(hex(randomblob(5))), o.id, '', '', s.type, '[]', s.position - 100, 1, s.attribute, o.created_at, s.section, s.source, s.name
	FROM organizations AS o CROSS JOIN profile_standard AS s;
CREATE TRIGGER organizations_standard_fields AFTER INSERT ON organizations BEGIN
	INSERT INTO profile_fields (id, org, label, hint, type, options, position, hidden, directory_attribute, created_at, section, source, standard)
		SELECT 'Xf' || upper(hex(randomblob(5))), new.id, '', '', s.type, '[]', s.position - 100, 1, s.attribute, new.created_at, s.section, s.source, s.name
		FROM profile_standard AS s;
END;
`

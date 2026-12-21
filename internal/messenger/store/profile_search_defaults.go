package store

// stepStandardSearched has search find people by what the standard profile
// fields say from the start, as Slack's: an organization made from now on
// has them so, and one there already where nobody chose otherwise. They
// began unsearched, so an administrator can only have turned one off again
// after turning it on, in two publishings of the fields: an organization
// whose fields were never published, or once, has them as they came. Any
// other keeps what it has.
const stepStandardSearched = `
ALTER TABLE profile_standard ADD COLUMN searchable INTEGER NOT NULL DEFAULT 1;
DROP TRIGGER organizations_standard_fields;
CREATE TRIGGER organizations_standard_fields AFTER INSERT ON organizations BEGIN
	INSERT INTO profile_fields (id, org, label, hint, type, options, position, hidden, directory_attribute, created_at, section, source, standard, searchable)
		SELECT 'Xf' || upper(hex(randomblob(5))), new.id, '', '', s.type, '[]', s.position - 100, 1, s.attribute, new.created_at, s.section, s.source, s.name, s.searchable
		FROM profile_standard AS s;
END;
UPDATE profile_fields SET searchable = 1 WHERE searchable = 0
	AND standard IN (SELECT name FROM profile_standard WHERE searchable = 1)
	AND (position < 0 OR (SELECT count(*) FROM audit_events AS a WHERE a.org = profile_fields.org AND a.action = 'profile_fields_changed') = 1);
`

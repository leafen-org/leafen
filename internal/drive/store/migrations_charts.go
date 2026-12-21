package store

// chartsNamed has a document's or a presentation's charts kept linked to a
// spreadsheet name it as the drive now has one item name another
// (v3/property_items.go): a link the drive didn't check isn't followed. Those
// kept before are named so where the spreadsheet is the file's owner's own,
// or in the same shared drive. Of any other, no one can say whether whoever
// wrote it could read the spreadsheet; its chart stays as it is, and is
// linked again from the menu.
const chartsNamed = `
UPDATE files SET app_properties = (
	SELECT json_group_object(p.key, CASE WHEN p.key LIKE 'leafenChart.%' AND EXISTS (
		SELECT 1 FROM files s WHERE s.id = substr(p.value, 1, instr(p.value, ' ') - 1) AND (s.owner_id = files.owner_id OR s.drive_id = files.drive_id)
	) THEN 'drive:' || p.value ELSE p.value END) FROM json_each(files.app_properties) p
) WHERE app_properties LIKE '%"leafenChart.%' AND json_valid(app_properties);
`

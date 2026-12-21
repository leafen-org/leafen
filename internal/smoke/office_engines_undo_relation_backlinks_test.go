package smoke

// relationPropertyBacklinksAsLinksRead is the relation property's backlinks
// trigger as the migration that made it read links left it, from before the
// office's: the one native_relation_backlinks_two_way takes the place of, made
// again as that migration is undone (undoneAfterTheOffice).
const relationPropertyBacklinksAsLinksRead = "CREATE TRIGGER `leafen_page_backlinks_relation_property`\n" +
	"\t\tAFTER UPDATE OF `type`, `config` ON `leafen_database_properties`\n" +
	"\t\tWHEN (OLD.`type` = 'relation' OR NEW.`type` = 'relation')\n" +
	"\t\t\tAND (OLD.`type` IS NOT NEW.`type` OR (CASE WHEN json_valid(OLD.`config`)\n" +
	"\t\t\tTHEN IFNULL(json_extract(OLD.`config`, '$.relatedPropertyId'), '') ELSE '' END) IS NOT (CASE WHEN json_valid(NEW.`config`)\n" +
	"\t\t\tTHEN IFNULL(json_extract(NEW.`config`, '$.relatedPropertyId'), '') ELSE '' END)\n" +
	"\t\t\t\tOR (CASE WHEN json_valid(OLD.`config`) THEN (CASE WHEN json_valid(OLD.`config`)\n" +
	"\t\t\tTHEN IFNULL(json_extract(OLD.`config`, '$.relatedPropertyId'), '') ELSE '' END) NOT IN ('', OLD.`id`)\n" +
	"\t\t\tOR IFNULL(json_extract(OLD.`config`, '$.relationSymmetric'), 0) = 1\n" +
	"\t\t\t\tAND IFNULL(json_extract(OLD.`config`, '$.relationDatabaseId'), '') = OLD.`data_source_id`\n" +
	"\t\t\tELSE 0 END) IS NOT (CASE WHEN json_valid(NEW.`config`) THEN (CASE WHEN json_valid(NEW.`config`)\n" +
	"\t\t\tTHEN IFNULL(json_extract(NEW.`config`, '$.relatedPropertyId'), '') ELSE '' END) NOT IN ('', NEW.`id`)\n" +
	"\t\t\tOR IFNULL(json_extract(NEW.`config`, '$.relationSymmetric'), 0) = 1\n" +
	"\t\t\t\tAND IFNULL(json_extract(NEW.`config`, '$.relationDatabaseId'), '') = NEW.`data_source_id`\n" +
	"\t\t\tELSE 0 END)) BEGIN\n" +
	"\t\t\tDELETE FROM `leafen_block_page_references` WHERE `block_id` IN (\n" +
	"\t\t\t\tSELECT 'cell:' || `cell`.`row_id` || ':' || `cell`.`property_id` FROM `leafen_database_row_values` `cell` WHERE `cell`.`owner` = NEW.`owner` AND `cell`.`page_id` = NEW.`page_id` AND `cell`.`property_id` = NEW.`id`);\n" +
	"\t\t\tINSERT INTO `leafen_block_page_references` (`workspace_id`, `source_page_id`, `block_id`, `source_position`, `target_page_id`)\n" +
	"\t\tSELECT `workspace_id`, `source_page_id`, `block_id`, `source_position`, `target_page_id`\n" +
	"\t\tFROM (\n" +
	"\t\t\tSELECT `cell`.`workspace_id` AS `workspace_id`, `cell`.`row_id` AS `source_page_id`, 'cell:' || `cell`.`row_id` || ':' || `cell`.`property_id` AS `block_id`, '0' AS `source_position`, trim(json_extract((CASE WHEN `span`.`type` = 'object' THEN `span`.`value` ELSE '{}' END), '$.pageId')) AS `target_page_id`\n" +
	"\t\t\tFROM `leafen_database_row_values` `cell`, json_each((CASE WHEN json_valid(`cell`.`spans`) THEN CASE WHEN json_type(`cell`.`spans`) = 'array'\n" +
	"\t\t\tTHEN `cell`.`spans` ELSE '[]' END ELSE '[]' END)) `span`\n" +
	"\t\t\tWHERE `cell`.`owner` = NEW.`owner` AND `cell`.`page_id` = NEW.`page_id` AND `cell`.`property_id` = NEW.`id` AND `cell`.`type` IN ('title', 'rich_text') AND json_extract((CASE WHEN `span`.`type` = 'object' THEN `span`.`value` ELSE '{}' END), '$.mention') = 'page'\n" +
	"\t\t\t\tAND json_type((CASE WHEN `span`.`type` = 'object' THEN `span`.`value` ELSE '{}' END), '$.pageId') = 'text'\n" +
	"\t\t\tUNION ALL\n" +
	"\t\t\tSELECT `cell`.`workspace_id` AS `workspace_id`, `cell`.`row_id` AS `source_page_id`, 'cell:' || `cell`.`row_id` || ':' || `cell`.`property_id` AS `block_id`, '0' AS `source_position`, (SELECT CASE\n" +
	"\t\t\t\tWHEN `named`.`uuid` = '' OR (EXISTS (SELECT 1 FROM `leafen_pages` `here` WHERE `here`.`id` = `named`.`part`)\n" +
	"\t\t\t\t\tOR EXISTS (SELECT 1 FROM `leafen_database_containers` `here` WHERE `here`.`id` = `named`.`part`)) THEN `named`.`part`\n" +
	"\t\t\t\tWHEN `named`.`part` GLOB '[a-z]*-*' AND `named`.`part` NOT GLOB '*[^a-z0-9-]*' AND instr(`named`.`part`, '--') = 0\n" +
	"\t\t\t\t\tAND NOT (EXISTS (SELECT 1 FROM `leafen_pages` `here` WHERE `here`.`id` = `named`.`uuid`)\n" +
	"\t\t\t\t\tOR EXISTS (SELECT 1 FROM `leafen_database_containers` `here` WHERE `here`.`id` = `named`.`uuid`)) THEN `named`.`part`\n" +
	"\t\t\t\tELSE `named`.`uuid` END\n" +
	"\t\t\tFROM (SELECT `part`, CASE\n" +
	"\t\t\t\t\tWHEN length(`part`) BETWEEN 32 AND 133 AND substr(`part`, -32) NOT GLOB '*[^0-9a-f]*'\n" +
	"\t\t\t\t\t\tAND (length(`part`) = 32 OR length(`part`) > 33 AND substr(`part`, -33, 1) = '-' AND `part` NOT GLOB '*[^A-Za-z0-9_-]*')\n" +
	"\t\t\t\t\tTHEN substr(`part`, -32, 8) || '-' || substr(`part`, -24, 4) || '-' || substr(`part`, -20, 4) || '-' ||\n" +
	"\t\t\t\t\t\tsubstr(`part`, -16, 4) || '-' || substr(`part`, -12)\n" +
	"\t\t\t\t\tELSE '' END AS `uuid`\n" +
	"\t\t\t\tFROM (SELECT (SELECT trim(substr(`rest`, 1, min(instr(`rest` || '/', '/'), instr(`rest` || '?', '?'), instr(`rest` || '#', '#')) - 1))\n" +
	"\t\t\t\tFROM (SELECT CASE\n" +
	"\t\t\t\t\tWHEN lower(`link`) LIKE 'leafen://page/%' THEN substr(`link`, 15)\n" +
	"\t\t\t\t\tWHEN `root` > 0 AND (`under` = 0 OR `root` < `under`) THEN substr(`link`, `root` + 3)\n" +
	"\t\t\t\t\tWHEN `under` > 0 THEN substr(`link`, `under` + 7)\n" +
	"\t\t\t\t\tELSE '' END AS `rest`\n" +
	"\t\t\t\tFROM (SELECT `link`, instr(lower(`link`), '/p/') AS `root`, instr(`link`, '/pages/') AS `under`\n" +
	"\t\t\t\tFROM (SELECT trim(json_extract((CASE WHEN `span`.`type` = 'object' THEN `span`.`value` ELSE '{}' END), '$.link')) AS `link`)))) AS `part`)) `named`)\n" +
	"\t\t\tFROM `leafen_database_row_values` `cell`, json_each((CASE WHEN json_valid(`cell`.`spans`) THEN CASE WHEN json_type(`cell`.`spans`) = 'array'\n" +
	"\t\t\tTHEN `cell`.`spans` ELSE '[]' END ELSE '[]' END)) `span`\n" +
	"\t\t\tWHERE `cell`.`owner` = NEW.`owner` AND `cell`.`page_id` = NEW.`page_id` AND `cell`.`property_id` = NEW.`id` AND `cell`.`type` IN ('title', 'rich_text') AND json_type((CASE WHEN `span`.`type` = 'object' THEN `span`.`value` ELSE '{}' END), '$.link') = 'text'\n" +
	"\t\t\t\tAND IFNULL(json_extract((CASE WHEN `span`.`type` = 'object' THEN `span`.`value` ELSE '{}' END), '$.mention'), '') = ''\n" +
	"\t\t\tUNION ALL\n" +
	"\t\t\tSELECT `cell`.`workspace_id` AS `workspace_id`, `cell`.`row_id` AS `source_page_id`, 'cell:' || `cell`.`row_id` || ':' || `cell`.`property_id` AS `block_id`, '0' AS `source_position`, trim(CAST(`item`.`value` AS TEXT)) AS `target_page_id`\n" +
	"\t\t\tFROM `leafen_database_row_values` `cell`, json_each((CASE WHEN json_valid(`cell`.`value`) THEN CASE WHEN json_type(`cell`.`value`) = 'array'\n" +
	"\t\t\tTHEN `cell`.`value` ELSE '[]' END ELSE '[]' END)) `item`\n" +
	"\t\t\tWHERE `cell`.`owner` = NEW.`owner` AND `cell`.`page_id` = NEW.`page_id` AND `cell`.`property_id` = NEW.`id` AND `cell`.`type` = 'relation' AND `item`.`type` = 'text'\n" +
	"\t\t\t\tAND NOT EXISTS (SELECT 1 FROM `leafen_database_properties` `pair_property`\n" +
	"\t\t\tWHERE `pair_property`.`id` = `cell`.`property_id`\n" +
	"\t\t\t\tAND (CASE WHEN json_valid(`pair_property`.`config`) THEN (CASE WHEN json_valid(`pair_property`.`config`)\n" +
	"\t\t\tTHEN IFNULL(json_extract(`pair_property`.`config`, '$.relatedPropertyId'), '') ELSE '' END) NOT IN ('', `pair_property`.`id`)\n" +
	"\t\t\tOR IFNULL(json_extract(`pair_property`.`config`, '$.relationSymmetric'), 0) = 1\n" +
	"\t\t\t\tAND IFNULL(json_extract(`pair_property`.`config`, '$.relationDatabaseId'), '') = `pair_property`.`data_source_id`\n" +
	"\t\t\tELSE 0 END))\n" +
	"\t\t)\n" +
	"\t\tWHERE `target_page_id` != ''\n" +
	"\t\tGROUP BY `block_id`, `target_page_id`;\n" +
	"\t\tEND"

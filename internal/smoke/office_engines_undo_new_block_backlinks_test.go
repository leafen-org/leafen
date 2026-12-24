package smoke

// newBlockBacklinksAsAlwaysRead is the trigger that reads a new block's
// backlinks as the schema baseline makes it: the one
// native_page_backlinks_new_blocks takes the place of, made again as that
// migration is undone (undoneLater).
const newBlockBacklinksAsAlwaysRead = "CREATE TRIGGER `leafen_page_backlinks_block_insert`\n" +
	"\t\tAFTER INSERT ON `leafen_blocks` BEGIN\n" +
	"\t\t\tDELETE FROM `leafen_block_page_references` WHERE `block_id` = NEW.`id`;\n" +
	"\t\t\tINSERT INTO `leafen_block_page_references`\n" +
	"\t\t\t\t(`workspace_id`, `source_page_id`, `block_id`, `source_position`, `target_page_id`)\n" +
	"\t\t\tSELECT `workspace_id`, `source_page_id`, `block_id`, `source_position`, `target_page_id`\n" +
	"\t\t\tFROM (\n" +
	"\t\t\t\tSELECT `workspace_id`, `source_page_id`, `block_id`, `source_position`, `target_page_id`\n" +
	"\t\t\t\tFROM `leafen_block_page_reference_source` WHERE `block_id` = NEW.`id`\n" +
	"\t\t\t\tUNION\n" +
	"\t\t\t\tSELECT NEW.`workspace_id` AS `workspace_id`, NEW.`page_id` AS `source_page_id`,\n" +
	"\t\t\t\t\tNEW.`id` AS `block_id`, NEW.`position` AS `source_position`, `target_page_id`\n" +
	"\t\t\t\tFROM `leafen_block_text_page_references` WHERE `block_id` = NEW.`id`\n" +
	"\t\t\t)\n" +
	"\t\t\tGROUP BY `block_id`, `target_page_id`;\n" +
	"\t\tEND"

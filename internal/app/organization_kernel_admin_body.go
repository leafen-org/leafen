package app

// The Admin API body reader the organization module's requests read their
// bodies with (notion_admin_api_body.go), and the body put back to be read
// again, so a request binds into its change and into which of its fields it
// sent (page_metadata_sent_fields.go).

type NotionAdminBody = notionAdminBody

var (
	ReadNotionAdminBody   = readNotionAdminBody
	RereadableRequestBody = rereadableRequestBody
)

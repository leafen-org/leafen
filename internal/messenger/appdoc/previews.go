package appdoc

// RichPreviews are an app's Work Object previews, as Slack's manifest says
// them: whether they are on, the kinds of things of its own system it
// previews (entity types), whether a task's label leaves out its ID, and the
// domains its embedded previews may come from.
type RichPreviews struct {
	Active          bool     `json:"is_active"`
	EntityTypes     []string `json:"entity_types"`
	DomainAllowlist []string `json:"domain_allowlist,omitempty"`
	AllowSameOrigin bool     `json:"allow_same_origin,omitempty"`
	Slug            struct {
		HideDisplayID bool `json:"hide_display_id,omitempty"`
	} `json:"slug,omitzero"`
}

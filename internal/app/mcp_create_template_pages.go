package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// notion-create-pages' as_template and full_width, as Notion's MCP takes
// them: a page given as_template is
// made one of its parent database's templates — a database or data source
// parent only, not with template_id —, its properties and content the
// template's, as the database's "새 템플릿" makes one and its page is then
// written; full_width sets a page's width as it is made, a database page's
// for that page only. A call of templates and pages makes them in order, one
// by one, as a database's pages are.

// createMCPPagesLooked makes the pages, templates among them, and sets the
// widths given.
func createMCPPagesLooked(
	ctx context.Context, request *mcp.CallToolRequest, app core.App, input notionMCPCreatePagesInput,
) (*mcp.CallToolResult, notionMCPCreatePagesOutput, error) {
	// Parent "memory" is the person's Memories database (mcp_memory_parent.go).
	input, err := mcpMemoryParentPlaced(ctx, app, input)
	if err != nil {
		return nil, notionMCPCreatePagesOutput{}, err
	}
	templates := false
	for _, definition := range input.Pages {
		templates = templates || definition.AsTemplate != nil && *definition.AsTemplate
	}
	var (
		result *mcp.CallToolResult
		output notionMCPCreatePagesOutput
	)
	if templates {
		output, err = createMCPPagesWithTemplates(ctx, request, app, input)
	} else {
		result, output, err = createMCPPagesPlaced(ctx, request, app, input)
	}
	if err != nil || result != nil && result.IsError {
		return result, output, err
	}
	for index, page := range output.Pages {
		if index >= len(input.Pages) || input.Pages[index].FullWidth == nil || page.Duplicate {
			continue
		}
		if _, _, err := updateMCPPage(ctx, app, mcpUpdatePageInput{
			PageID: page.ID, Command: "update_properties", Properties: map[string]any{}, FullWidth: input.Pages[index].FullWidth, PageOnly: true,
		}); err != nil {
			at := index
			output.Warnings = append(output.Warnings, mcpMarkdownWarning{Index: &at, Code: "full_width_not_set",
				Message: "The page was made, but its width wasn't set: set it with notion-update-page's update_properties and full_width."})
		}
	}
	return result, output, nil
}

// createMCPPagesWithTemplates makes a call's pages in order, each template
// as createMCPTemplatePage makes it and each page as a call of its own.
func createMCPPagesWithTemplates(
	ctx context.Context, request *mcp.CallToolRequest, app core.App, input notionMCPCreatePagesInput,
) (notionMCPCreatePagesOutput, error) {
	if strings.TrimSpace(input.Parent.DatabaseID) == "" && strings.TrimSpace(input.Parent.DataSourceID) == "" {
		return notionMCPCreatePagesOutput{}, mcpInvalid("as_template makes a database's template: give the database as parent (data_source_id or database_id)")
	}
	output := notionMCPCreatePagesOutput{Pages: make([]notionMCPCreatedPage, 0, len(input.Pages))}
	for index, definition := range input.Pages {
		if definition.AsTemplate == nil || !*definition.AsTemplate {
			one := input
			one.Pages = []notionMCPCreatePageDefinition{definition}
			result, made, err := createMCPPagesPlaced(ctx, request, app, one)
			if err == nil && result != nil && result.IsError {
				err = mcpInvalid("the page at index %d wasn't made", index)
			}
			if err != nil {
				return output, mcpCreatedPagesPartly(app, output.Pages, len(input.Pages), mcpBodiesLeft{}, err)
			}
			output.Pages = append(output.Pages, made.Pages...)
			output.said(index, made.Warnings)
			continue
		}
		page, warnings, err := createMCPTemplatePage(ctx, app, input.Parent, definition)
		if err != nil {
			if len(output.Pages) == 0 {
				return output, mcpCreatePagesItemRefusal(err, len(input.Pages), index)
			}
			return output, mcpCreatedPagesPartly(app, output.Pages, len(input.Pages), mcpBodiesLeft{}, err)
		}
		output.Pages = append(output.Pages, page)
		output.said(index, warnings)
	}
	return output, nil
}

// createMCPTemplatePage makes one of the parent database's templates, as
// its "새 템플릿" does (database_toolbar_config_template_mutation.go), then
// writes its values, icon and cover and its content as notion-update-page
// writes a template's page.
func createMCPTemplatePage(
	ctx context.Context, app core.App, parent notionMCPCreatePagesParent, definition notionMCPCreatePageDefinition,
) (notionMCPCreatedPage, []mcpMarkdownWarning, error) {
	if strings.TrimSpace(definition.TemplateID) != "" {
		return notionMCPCreatedPage{}, nil, mcpInvalid("as_template can't go with template_id: a template is made from its own properties and content")
	}
	if definition.IsSkill != nil && *definition.IsSkill {
		return notionMCPCreatedPage{}, nil, mcpSkillPageUnsupported()
	}
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return notionMCPCreatedPage{}, nil, err
	}
	for _, id := range []*string{&parent.DatabaseID, &parent.DataSourceID} {
		if strings.TrimSpace(*id) != "" {
			*id = mcpLocalID(app, *id)
		}
	}
	dataSourceID, err := mcpCreatePagesDataSource(app, parent)
	if err != nil {
		return notionMCPCreatedPage{}, nil, err
	}
	location, err := loadMCPDataSourceLocation(app, dataSourceID)
	if err != nil {
		return notionMCPCreatedPage{}, nil, mcpRefusedUnlessStorage(errMCPPageMissing, err)
	}
	if authority.PagesNarrowed && !mcpAuthorityReachesPageID(app, authority, location.PageID) {
		return notionMCPCreatedPage{}, nil, errMCPOutsideTokenPages
	}
	path := "/pages/" + location.PageID + "/databases/" + location.ID + "/toolbar-config"
	read, err := mcpNativeCall(ctx, "GET", path, "", nil)
	if err != nil {
		return notionMCPCreatedPage{}, nil, err
	}
	if refused := mcpNativeRefusal(read); refused != nil {
		return notionMCPCreatedPage{}, nil, refused
	}
	config := databaseToolbarConfigMetadataResponse{}
	if encoded, err := json.Marshal(read.Body); err != nil || json.Unmarshal(encoded, &config) != nil {
		return notionMCPCreatedPage{}, nil, failedBecause(errMCPToolFailed, err)
	}
	// After the templates it holds, as the screen's "새 템플릿" places one.
	position := "m"
	if len(config.Templates) > 0 {
		position = config.Templates[len(config.Templates)-1].Position
	}
	position += "耀"
	templateID, name := uuid.NewString(), ""
	made, err := mcpNativeCall(ctx, "POST", path+"/mutations", "", databaseToolbarConfigMutationInput{
		RequestID: "mcp-template:" + templateID, ExpectedWorkspaceContentRevision: config.WorkspaceContentRevision,
		Operations: []databaseToolbarConfigMutationOperation{{Kind: "createTemplate", TemplateID: &templateID, Name: &name, Position: &position,
			Properties: json.RawMessage(`{}`)}},
	})
	if err != nil {
		return notionMCPCreatedPage{}, nil, err
	}
	if refused := mcpNativeRefusal(made); refused != nil {
		return notionMCPCreatedPage{}, nil, refused
	}
	// Its values, icon and cover, and its width, as a template page's are written.
	properties := definition.Properties
	if properties == nil {
		properties = map[string]any{}
	}
	_, written, err := updateMCPPage(ctx, app, mcpUpdatePageInput{
		PageID: templateID, Command: "update_properties", Properties: properties, Icon: definition.Icon, Cover: definition.Cover,
		FullWidth: definition.FullWidth, PageOnly: true,
	})
	if err != nil {
		return notionMCPCreatedPage{}, nil, mcpTemplateNotMade(app, location, templateID, err)
	}
	warnings := written.Warnings
	if strings.TrimSpace(definition.Content) != "" {
		_, body, err := updateMCPPage(ctx, app, mcpUpdatePageInput{
			PageID: templateID, Command: "replace_content", NewString: definition.Content, PageOnly: true,
			PreserveInternalLinks: definition.PreserveInternalLinks != nil && *definition.PreserveInternalLinks,
		})
		if err != nil {
			return notionMCPCreatedPage{}, nil, mcpTemplateNotMade(app, location, templateID, err)
		}
		warnings = append(warnings, body.Warnings...)
	}
	return notionMCPCreatedPage{
		ID: templateID, URL: mcpPageURL(authority, templateID),
		Properties: mcpCreatedUntitledLeftOut(mcpCreatedPageProperties(properties)),
	}, warnings, nil
}

// mcpTemplateNotMade takes back a template the call made and couldn't write
// what it gave — a value or a line that doesn't read, a body its person can't
// write — and says so before why, so a call sent again changed makes one
// template. Left behind unnamed and empty, the next call's stood beside it in
// the database's template menu (2026-12-22). One that can't be taken back,
// under a legal hold, is named with how to finish it.
func mcpTemplateNotMade(app core.App, location mcpDataSourceLocation, templateID string, cause error) error {
	if err := takeBackMCPTemplate(app, location, templateID); err != nil {
		app.Logger().Warn("leafen mcp template left part made", diagnosticCauseAttributes(err)...)
		return mcpInvalid("the template %s was made, but not all the call gave it was written (%s): finish it with notion-update-page on that ID, "+
			"or move it to the trash with notion-delete-pages", templateID, strings.TrimSpace(cause.Error()))
	}
	for sentinel, code := range map[error]string{errMCPToolInvalid: errorCodeMCPToolInvalid, errMCPScopeDenied: errorCodeMCPScopeDenied} {
		if said, found := strings.CutPrefix(cause.Error(), code+": "); found && errors.Is(cause, sentinel) {
			return fmt.Errorf("%w: no template was made: %s", sentinel, said)
		}
	}
	return cause
}

// takeBackMCPTemplate removes the template a call has just made, with what it
// wrote in it.
func takeBackMCPTemplate(app core.App, location mcpDataSourceLocation, templateID string) error {
	return app.RunInTransaction(func(txApp core.App) error {
		organizationID, err := loadLegalHoldWorkspaceOrganization(txApp, location.WorkspaceID)
		if err != nil {
			return err
		}
		if err := assertNoActiveLegalHoldForPermanentDelete(txApp, organizationID, legalHoldDeletionTarget{
			WorkspaceID: location.WorkspaceID, PageIDs: []string{templateID},
		}); err != nil {
			return err
		}
		announceDatabaseSettingsAfterCommit(txApp, location.PageID, location.ID, []string{templateID})
		return deleteDatabaseTemplatesForGood(txApp, []string{templateID})
	})
}

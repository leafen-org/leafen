package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// An agent gets and puts back a file of a database page's "Files & media"
// property as a block's (page_row_file_put.go).

func mcpRowFileOutput(target rowFileTarget, content graphFileBlockContent) leafenMCPFileOutput {
	output := mcpPageFileOutput("", content)
	output.PageID, output.Property = target.Row.RowID, target.PropertyName
	return output
}

// authorizeMCPRowFile finds a stored file in a database page's files
// property the connection may reach.
func authorizeMCPRowFile(
	app core.App, authority mcpAuthority, pageID, property, fileID string, requirement permissionRequirement,
) (rowFileTarget, error) {
	rowID, property, fileID := mcpLocalID(app, pageID), writtenPropertyName(property), strings.TrimSpace(fileID)
	if rowID == "" || property == "" || fileID == "" {
		return rowFileTarget{}, mcpInvalid("page_id names the database item, property the file property, and file_id the file in it")
	}
	row, err := authorizeDatabaseRowPage(app, authority.PrincipalID, rowID, requirement)
	if err != nil {
		return rowFileTarget{}, mcpRowFileRefused(app, authority, pageID, rowID, property, err)
	}
	if _, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{PageChecked: true, WorkspaceID: row.WorkspaceID}, requirement); err != nil {
		return rowFileTarget{}, mcpRefusedUnlessStorage(errMCPOutsideConnection, err)
	}
	target, err := rowFileIn(app, authority.PrincipalID, row, property, fileID)
	var missing rowFileMissing
	if errors.As(err, &missing) {
		return rowFileTarget{}, fmt.Errorf("%w: %s", errMCPToolInvalid, missing.Error())
	}
	if err != nil {
		return rowFileTarget{}, failedBecause(errMCPToolFailed, err)
	}
	return target, nil
}

// mcpRowFileRefused says why a database page's file was refused, as every
// write to a page says it (page_write_refusal.go), page as written: an item
// this account may only view is refused for that, one in the trash says to
// restore it, a page it reads that is no database's item says so and how a
// page's own files are named, and a page it can't reach is not found, as
// every tool given a page says it (mcpNotFound). What it reaches outside the
// connection's workspaces is refused as such.
func mcpRowFileRefused(app core.App, authority mcpAuthority, page, rowID, property string, err error) error {
	target := mcpPageWriteTarget{
		then: "replace its file", unreached: mcpNotFound("page", page),
		noItem: mcpInvalid("page %s is no database item, so it holds no files property %q: page_id names a database item; "+
			"a file in a page's body is named by block_id, as notion-fetch gives it", strings.TrimSpace(page), property),
	}
	if refused, answer := mcpPageWrite(app, authority, rowID, err, true, target); refused {
		return answer
	}
	return mcpRefusedUnlessStorage(target.unreached, err)
}

func getMCPRowFile(app core.App, authority mcpAuthority, input leafenMCPGetFileInput) (*mcp.CallToolResult, leafenMCPFileOutput, error) {
	target, err := authorizeMCPRowFile(app, authority, input.PageID, input.Property, input.FileID, permissionWorkspaceRead)
	if err != nil {
		return nil, leafenMCPFileOutput{}, err
	}
	content := target.content()
	read, err := authorizeProductFileRead(app, authority.PrincipalID, content.FileID)
	if err != nil {
		return nil, leafenMCPFileOutput{}, mcpFileToolError(err)
	}
	read.Filesystem.Close()
	secret, err := fileDownloadCapabilitySecret(app)
	if err != nil {
		return nil, leafenMCPFileOutput{}, failedBecause(errMCPToolFailed, err)
	}
	token, expiresAt, err := sealFileDownloadCapabilityToken(secret, authority.PrincipalID, content.FileID, time.Now().UTC())
	if err != nil {
		return nil, leafenMCPFileOutput{}, failedBecause(errMCPToolFailed, err)
	}
	// Its path ends with the file's name, as every hosted file's does (fileCapabilityNamedPath).
	downloadURL, err := mcpServerURL(authority.Resource, fileCapabilityNamedPath(token, read.Record.GetString("original_name")))
	if err != nil {
		return nil, leafenMCPFileOutput{}, failedBecause(errMCPToolFailed, err)
	}
	output := mcpRowFileOutput(target, content)
	output.DownloadURL, output.DownloadExpiresAt = downloadURL, mcpTimestamp(expiresAt, authority.clock())
	return nil, output, nil
}

func replaceMCPRowFile(ctx context.Context, app core.App, authority mcpAuthority, input leafenMCPReplaceFileInput) (*mcp.CallToolResult, leafenMCPFileOutput, error) {
	baseVersion := strings.TrimSpace(input.BaseVersion)
	if baseVersion == "" && !input.AsCopy {
		return nil, leafenMCPFileOutput{}, mcpInvalid("replacing a file needs base_version, the version it replaces (leafen_get_file), or as_copy to keep both")
	}
	target, err := authorizeMCPRowFile(app, authority, input.PageID, input.Property, input.FileID, permissionWorkspaceWrite)
	if err != nil {
		return nil, leafenMCPFileOutput{}, err
	}
	record, err := mcpAttachableFile(app, authority, input.FileUploadID, target.Row.WorkspaceID)
	if err != nil {
		return nil, leafenMCPFileOutput{}, err
	}
	identity := mcpNotionIdentity(authority, target.Row.WorkspaceID)
	written, err := putRowFile(ctx, app, authority.PrincipalID, target, rowFilePut{
		Record: record, BaseVersion: baseVersion, AsCopy: input.AsCopy,
		MutationID: "mcp-file-replace:" + mcpFileMutationID(authority, "replace"),
		Authorize: func(txApp core.App) (pageAuthorization, error) {
			current, err := authorizeNotionDatabaseRowPageCurrent(txApp, identity, target.Row.RowID, permissionWorkspaceWrite)
			if err != nil {
				// Why, by the table, once the change is over.
				return pageAuthorization{}, err
			}
			if current.Authority.ContainerPageID != target.Row.ContainerPageID {
				return pageAuthorization{}, errMCPChangedMeanwhile
			}
			if _, err := selectMCPWorkspace(txApp, authority, mcpWorkspaceInput{PageChecked: true, WorkspaceID: target.Row.WorkspaceID}, permissionWorkspaceWrite); err != nil {
				return pageAuthorization{}, mcpRefusedUnlessStorage(errMCPOutsideConnection, err)
			}
			return current.Page, nil
		},
		Again: func(txApp core.App) (rowFileTarget, error) {
			return authorizeMCPRowFile(txApp, authority, target.Row.RowID, target.PropertyID, input.FileID, permissionWorkspaceWrite)
		},
	})
	var conflict mcpFileVersionConflict
	if errors.As(err, &conflict) {
		return nil, leafenMCPFileOutput{}, conflict
	}
	if errors.Is(err, errMCPToolInvalid) || errors.Is(err, errMCPScopeDenied) {
		return nil, leafenMCPFileOutput{}, err
	}
	if refused, answer := mcpPageWrite(app, authority, target.Row.RowID, err, true, mcpPageWriteTarget{
		then: "replace its file", unreached: errMCPChangedMeanwhile,
	}); refused {
		return nil, leafenMCPFileOutput{}, answer
	}
	if err != nil {
		return nil, leafenMCPFileOutput{}, mcpFileToolError(err)
	}
	return nil, mcpRowFileOutput(target, written), nil
}

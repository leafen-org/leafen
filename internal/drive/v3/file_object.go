package v3

import (
	"database/sql"
	"encoding/json"
	"path"
	"strconv"
	"strings"
)

// resource is the item as the API's file resource for a person who may do
// what role allows with it, in its contract's shape
// (contracts/drive-files-wire.json).
func (item *file) resource(person member, role string) *fileWire {
	resource := &fileWire{
		Kind: "drive#file", ID: item.ID, Name: item.Name, MimeType: item.MimeType,
		Description: item.Description, Starred: item.Starred, RemovedByMe: item.Removed, Trashed: item.Trashed,
		ExplicitlyTrashed: item.ExplicitlyTrashed, CreatedTime: item.Created, ModifiedTime: item.Modified,
		Version: strconv.FormatInt(item.Version, 10), Spaces: []string{"drive"},
		OwnedByMe: item.Owner.Valid && item.Owner.String == person.UserID, Shared: item.Shared,
		ViewedByMe: item.ViewedByMe.Valid, ModifiedByMe: item.ModifiedByMe.Valid,
		WritersCanShare: item.WritersCanShare, CopyRequiresWriterPermission: item.CopyNeedsWriter,
		InheritedPermissionsDisabled: item.InheritedOff,
		DownloadRestrictions:         downloadRestrictions(item),
		IsAppAuthorized:              true,
		// Every item's ID is past guessing: no link was ever made safer by a key beside it.
		LinkShareMetadata: linkShareMetadataWire{SecurityUpdateEligible: false, SecurityUpdateEnabled: true},
		WebViewLink:       person.origin + "/drive/file/d/" + item.ID + "/view",
		Capabilities:      capabilities(item, person, role),
		// Leafen's: the description with its formatting, where it has any.
		LeafenDescription: item.describedIn(),
		LeafenSignature:   item.Signatures.String,
		LeafenPagesWanted: item.wantsPages(role),
		QuotaBytesUsed:    "0",
	}
	shown := item.thumbnailShown(person, role)
	resource.HasThumbnail, resource.ThumbnailVersion, resource.ThumbnailLink = shown.has, shown.version, shown.link
	resource.ImageMediaMetadata = shown.size
	item.addMedia(resource)
	if item.Sharer.Valid && item.SharedAt.Valid {
		resource.SharingUser = userOf(item.Sharer.String, item.SharerName.String, item.SharerEmail.String, person)
	}
	if item.isFolder() {
		resource.WebViewLink = person.origin + "/drive/folders/" + item.ID
		resource.FolderColorRgb = "#8f8f8f"
	}
	if item.Parent.Valid {
		resource.Parents = []string{item.Parent.String}
	}
	if item.Drive.Valid {
		augmented := item.Shared && !item.isDriveTop()
		resource.DriveID, resource.HasAugmentedPermissions = item.Drive.String, &augmented
	} else if item.Owner.Valid {
		resource.Owners = []driveUserWire{user(item.Owner.String, item.OwnerName, item.OwnerEmail, person)}
	}
	if item.LastModifier.Valid {
		resource.LastModifyingUser = userOf(item.LastModifier.String, item.ModifierName, item.ModifierEmail, person)
	}
	if item.Size.Valid {
		// What it takes of the storage: its content, and the earlier versions that stay for good.
		resource.Size = strconv.FormatInt(item.Size.Int64, 10)
		resource.QuotaBytesUsed = strconv.FormatInt(item.Size.Int64+item.KeptBytes, 10)
	}
	if item.Color.Valid {
		resource.FolderColorRgb = item.Color.String
	}
	if item.Trashed && item.TrashedTime.Valid {
		resource.TrashedTime = item.TrashedTime.String
		if item.Trasher.Valid {
			resource.TrashingUser = userOf(item.Trasher.String, item.TrasherName.String, item.TrasherEmail.String, person)
		}
	}
	for _, restriction := range item.restrictions() {
		resource.ContentRestrictions = append(resource.ContentRestrictions, restriction.resource(person))
	}
	resource.MD5Checksum, resource.SHA256Checksum, resource.SHA1Checksum = item.MD5.String, item.SHA256.String, item.SHA1.String
	if item.HeadRevision.Valid {
		resource.HeadRevisionID = item.HeadRevision.String
		if mayTakeContent(item, role) {
			if exports(item.MimeType, item.Name) {
				resource.ExportLinks = map[string]string{"text/plain": person.origin + Root + "files/" + item.ID + "/export?mimeType=text/plain"}
			}
			resource.WebContentLink = person.origin + "/drive/file/d/" + item.ID + "/view?download=1"
		}
	}
	// Leafen's: a file whose text the search has only the start of, or none.
	if item.Searched.Valid {
		resource.LeafenSearchedText = item.Searched.String
	} else if item.Size.Int64 > textMost && (plainText(item.MimeType) || SearchesText != nil && SearchesText(item.MimeType, item.Name)) {
		resource.LeafenSearchedText = "unread"
	}
	resource.OriginalFilename = item.OriginalName.String
	if extension := strings.TrimPrefix(path.Ext(item.Name), "."); extension != "" && !item.isFolder() && !item.isShortcut() {
		resource.FileExtension = extension
		resource.FullFileExtension = strings.TrimPrefix(item.Name[strings.Index(item.Name, "."):], ".")
	}
	resource.ViewedByMeTime, resource.ModifiedByMeTime = item.ViewedByMe.String, item.ModifiedByMe.String
	resource.SharedWithMeTime, resource.SpamByMeTime = item.SharedAt.String, item.SpamSince.String
	if item.isShortcut() && item.ShortcutTarget.Valid {
		resource.ShortcutDetails = &shortcutDetailsWire{TargetID: item.ShortcutTarget.String, TargetMimeType: item.TargetType.String}
	}
	resource.Properties, resource.AppProperties = keptProperties(item.Properties), keptProperties(item.AppProperties)
	return resource
}

// keptProperties is a key-value map as it is kept, nil for none.
func keptProperties(kept sql.NullString) map[string]string {
	var properties map[string]string
	if !kept.Valid || json.Unmarshal([]byte(kept.String), &properties) != nil || len(properties) == 0 {
		return nil
	}
	return properties
}

// user is a person as the API's user resource.
func user(id, name, email string, person member) driveUserWire {
	return driveUserWire{Kind: "drive#user", DisplayName: name, EmailAddress: email, Me: id == person.UserID, PermissionID: id}
}

// userOf is user, for a field that holds one where there is one.
func userOf(id, name, email string, person member) *driveUserWire {
	one := user(id, name, email, person)
	return &one
}

// downloadRestrictions is who may download, copy and print an item, as
// Google's downloadRestrictions says it: restricted for readers (commenters
// and viewers) — copyRequiresWriterPermission — and for writers too, which
// restricts readers as well. The item's own is what is set on it; the
// effective one takes in its shared drive's setting, whichever is narrower
// (mayTakeContent goes by the same).
func downloadRestrictions(item *file) downloadRestrictionsWire {
	return downloadRestrictionsWire{
		ItemDownloadRestriction: downloadRestrictionWire{RestrictedForReaders: item.CopyNeedsWriter || item.WritersRestricted,
			RestrictedForWriters: item.WritersRestricted},
		EffectiveDownloadRestrictionWithContext: downloadRestrictionWire{
			RestrictedForReaders: item.CopyNeedsWriter || item.WritersRestricted || item.Rules.has(ruleReadersDontCopy|ruleWritersDontCopy|ruleProtectedFromReaders|ruleProtectedFromWriters),
			RestrictedForWriters: item.WritersRestricted || item.Rules.has(ruleWritersDontCopy|ruleProtectedFromWriters)},
	}
}

// capabilities are what a person may do with an item, as the Drive API answers
// them, from their role on it; what their role on its folder decides,
// resourceOf says (canTrash and canMoveItemWithinDrive, manages; canUntrash,
// mayRestore).
func capabilities(item *file, person member, role string) fileCapabilitiesWire {
	writer := atLeast(role, "writer")
	owner := role == "owner"
	manager := owner || item.Drive.Valid && atLeast(role, "fileOrganizer")
	organizer := owner || item.Drive.Valid && role == "organizer"
	content := !item.isFolder() && !item.isShortcut()
	readCopies := mayTakeContent(item, role)
	locked, ownerOnly := item.locked()
	open := writer && !locked
	return fileCapabilitiesWire{
		CanEdit:                               open,
		CanRename:                             open,
		CanModifyContentRestriction:           writer && (!locked || !ownerOnly || ownsLocks(item, role)),
		CanModifyEditorContentRestriction:     writer && !locked,
		CanModifyOwnerContentRestriction:      ownsLocks(item, role) && !locked,
		CanRemoveContentRestriction:           locked && writer && (!ownerOnly || ownsLocks(item, role)),
		CanComment:                            atLeast(role, "commenter"),
		CanAddChildren:                        item.isFolder() && writer,
		CanRemoveChildren:                     item.isFolder() && writer,
		CanListChildren:                       item.isFolder() && atLeast(role, "reader"),
		CanModifyContent:                      content && open,
		CanDownload:                           readCopies,
		CanCopy:                               content && readCopies,
		CanShare:                              mayShare(item, role),
		CanDelete:                             organizer,
		CanMoveItemOutOfDrive:                 takesOut(item, role),
		CanReadRevisions:                      content && writer,
		CanChangeCopyRequiresWriterPermission: organizer,
		CanDisableInheritedPermissions:        item.isFolder() && organizer && item.Parent.Valid,
		CanEnableInheritedPermissions:         item.isFolder() && organizer,
		CanChangeViewersCanCopyContent:        organizer,
		CanChangeItemDownloadRestriction:      organizer,
		CanAddMyDriveParent:                   false,
		CanRemoveMyDriveParent:                false,
		CanReadDrive:                          item.Drive.Valid,
		CanAddFolderFromAnotherDrive:          bringsFolders(item, role),
		CanMoveChildrenWithinDrive:            item.isFolder() && (manager || !item.Drive.Valid && writer),
		CanMoveChildrenOutOfDrive:             item.isFolder() && takesOut(item, role),
		CanStartApproval:                      content && writer,
		CanChangeSecurityUpdateEnabled:        false,
		CanModifyLabels:                       atLeast(role, "writer") && !item.isFolder() && !item.isShortcut() && !item.Trashed,
		CanReadLabels:                         !item.isFolder() && !item.isShortcut(),
	}
}

// What the drive's screens ask of a file, and what is kept with one on a
// device to open it without the server (offlineKeeping.ts), which the
// drive's lists show then: the same, whichever page keeps it.
export const FILE_FIELDS =
  "id,name,mimeType,description,leafenDescription,starred,trashed,parents,size,quotaBytesUsed,modifiedTime,createdTime," +
  "viewedByMeTime,modifiedByMeTime,sharedWithMeTime,ownedByMe,shared,owners(displayName,emailAddress,me),sharingUser(displayName,emailAddress,me)," +
  "lastModifyingUser(displayName,emailAddress,me),folderColorRgb,shortcutDetails,capabilities,fileExtension,version," +
  "writersCanShare,copyRequiresWriterPermission,inheritedPermissionsDisabled,driveId,explicitlyTrashed,trashedTime," +
  "trashingUser(displayName,me),contentRestrictions(readOnly,reason,ownerRestricted),headRevisionId," +
  "downloadRestrictions,leafenSearchedText,leafenFromOutside,leafenOwnerOutside,leafenCreator(displayName,emailAddress,me),spamByMeTime,removedByMe,hasThumbnail,thumbnailLink,imageMediaMetadata,labelInfo,leafenPagesWanted,leafenSignature";

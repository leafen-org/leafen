// The shapes the drive's API answers in, as the screens read them: Google
// Drive API v3's resources and Leafen's beside them, with the fields asked
// of a file and of a shared drive. A file, a person, a permission, a request
// for access, a shared drive, what the drive tells of the person and of
// itself (about), the person's settings and what asks their attention
// (inbox) are the drive's contracts' (contracts/drive-*-wire.json): the
// screens read the fields they ask for of them.
import type { About as AboutRecord } from "./aboutWire.generated";
import type { Drive } from "./drivesWire.generated";
import type { DriveUser as UserRecord, FileResource } from "./filesWire.generated";
import type { Group as GroupRecord, Person as PersonRecord, PersonList as PersonListRecord } from "./peopleWire.generated";
import type { Permission as PermissionRecord } from "./permissionsWire.generated";
import type { Revision as RevisionRecord } from "./revisionsWire.generated";

export type { AccessProposal } from "./accessProposalsWire.generated";
export type { DriveCapabilities, DriveRestrictions } from "./drivesWire.generated";
export type { FileCapabilities } from "./filesWire.generated";

export const FOLDER = "application/vnd.google-apps.folder";
/** How deep folders go, as the drive (and Google) keeps them: a hundred levels below a drive's top. */
export const FOLDER_DEPTH = 100;
export const SHORTCUT = "application/vnd.google-apps.shortcut";
/** Who the drive's log says read a file by a link, with no sign-in (internal/drive/v3/anonymous.go). */
export const NO_SIGN_IN = "~anonymous";

/** A person, with the fields a screen asks for of them. */
export type DriveUser = Pick<UserRecord, "displayName" | "emailAddress" | "me"> & Partial<UserRecord>;

/** A file, with the fields a screen asks for of it. */
export type DriveFile = Pick<FileResource, "id" | "name" | "mimeType"> & Partial<FileResource>;

export const FILE_FIELDS =
  "id,name,mimeType,description,leafenDescription,starred,trashed,parents,size,quotaBytesUsed,modifiedTime,createdTime," +
  "viewedByMeTime,modifiedByMeTime,sharedWithMeTime,ownedByMe,shared,owners(displayName,emailAddress,me),sharingUser(displayName,emailAddress,me)," +
  "lastModifyingUser(displayName,emailAddress,me),folderColorRgb,shortcutDetails,capabilities,fileExtension,version," +
  "writersCanShare,copyRequiresWriterPermission,inheritedPermissionsDisabled,driveId,explicitlyTrashed,trashedTime," +
  "trashingUser(displayName,me),contentRestrictions(readOnly,reason,ownerRestricted),headRevisionId," +
  "downloadRestrictions,leafenSearchedText,leafenFromOutside,spamByMeTime,hasThumbnail,thumbnailLink,imageMediaMetadata,labelInfo,leafenPagesWanted,leafenSignature";

/** A file's version, with the fields the versions window asks for of it. */
export type Revision = Pick<RevisionRecord, "id" | "mimeType" | "modifiedTime" | "keepForever" | "size"> & Partial<RevisionRecord>;

/** An action in an item's history, and an item as it names it, as Google's Drive Activity API answers them. */
export type { DriveActivity as Activity, ActivityItem } from "./activityWire.generated";
/** A permission an action's detail names (permissionChange's addedPermissions and removedPermissions), as the Activity API's. */
export type ActivityPermission = {
  role: string;
  anyone?: object;
  domain?: object;
  user?: { displayName?: string; emailAddress?: string };
};


export type { Approval, ApprovalList, ApprovalStart } from "./approvalsWire.generated";

/** What a change of a shared drive's restrictions sends: those it changes, its download restriction's too. */
export type { DriveRestrictionsChange as RestrictionsChange } from "./drivesWire.generated";

/** A shared drive, with the fields a screen asks for of it (DRIVE_FIELDS, its details' more). */
export type SharedDrive = Pick<Drive, "id" | "name" | "createdTime" | "hidden" | "restrictions" | "capabilities"> & Partial<Drive>;

export const DRIVE_FIELDS = "id,name,themeId,colorRgb,backgroundImageLink,createdTime,hidden,restrictions,capabilities,memberCount";
export const THEMES = ["sky", "meadow", "dune", "rose", "slate", "violet", "teal", "sunset"] as const;

export type { Settings, SettingsChange } from "./settingsWire.generated";

export type { Inbox, InboxItem } from "./inboxWire.generated";

/** A change to a file's content, as the page that restores versions lists it. */
export type { VersionChange as Change } from "./versionsWire.generated";

/** Who has an item and how, with the fields a screen asks for of it. */
export type Permission = Pick<PermissionRecord, "id" | "type" | "role"> & Partial<PermissionRecord>;

/** Someone of the organization to share with, as people.list finds them, or as a screen names them. */
export type Person = Pick<PersonRecord, "permissionId" | "displayName" | "emailAddress"> & Partial<Pick<PersonRecord, "photoLink">>;

/** One of the server's groups, as people share with it. */
export type Group = Pick<GroupRecord, "groupId" | "displayName"> & Partial<Pick<GroupRecord, "memberCount">>;

/** Whom people.list finds. */
export type PersonList = Omit<PersonListRecord, "people" | "groups"> & { people: Person[]; groups?: Group[] };

export type { Workspace, WorkspaceChange, WorkspaceList } from "./workspacesWire.generated";

/** The person and their drive, with the fields the screens ask for of them (api.ts). */
export type About = Pick<AboutRecord, "user" | "rootFolderId" | "storageQuota"> & Partial<AboutRecord>;

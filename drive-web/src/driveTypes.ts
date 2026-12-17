// The shapes the drive's API answers in, as the screens read them: Google
// Drive API v3's resources and Leafen's beside them, with the fields asked
// of a file and of a shared drive. A file, a person, a permission, a request
// for access and a shared drive are the drive's contracts'
// (contracts/drive-*-wire.json): the screens read the fields they ask for of
// them.
import type { Drive, DriveRestrictions } from "./drivesWire.generated";
import type { DownloadRestriction, DriveUser as UserRecord, FileResource } from "./filesWire.generated";
import type { Permission as PermissionRecord } from "./permissionsWire.generated";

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

export type Revision = {
  id: string;
  /** The name a person gave the version in its editor's version history. */
  name?: string;
  mimeType: string;
  modifiedTime: string;
  keepForever: boolean;
  size: string;
  originalFilename?: string;
  lastModifyingUser?: DriveUser;
};

/** An action in an item's history, as Google's Drive Activity API answers it. */
/** An item as the history names it, with the folder it was in (Leafen's). */
export type ActivityItem = { name: string; title: string; mimeType: string; leafenParent?: ActivityItem };

export type ActivityPermission = {
  role: string;
  anyone?: object;
  domain?: object;
  user?: { displayName?: string; emailAddress?: string };
};

export type Activity = {
  primaryActionDetail: Record<string, Record<string, unknown>>;
  actors: { user?: { knownUser?: { personName: string; isCurrentUser?: boolean; displayName?: string } } }[];
  targets: { driveItem?: ActivityItem; fileComment?: { parent: ActivityItem } }[];
  timestamp: string;
};

export type Approval = {
  approvalId: string;
  targetFileId: string;
  status: "IN_PROGRESS" | "APPROVED" | "CANCELLED" | "DECLINED";
  createTime: string;
  completeTime?: string;
  dueTime?: string;
  initiator: DriveUser;
  reviewerResponses: { reviewer: DriveUser; response: "NO_RESPONSE" | "APPROVED" | "DECLINED" }[];
  fileContentChangeBehavior: string;
  /** What was said and done: whom a step asked, and the due time it put on or took off. */
  log: { time: string; kind: string; message: string; user: DriveUser; reviewers?: DriveUser[]; dueTime?: string }[];
};

/** What a change of a shared drive's restrictions sends: those it changes, its download restriction's too. */
export type RestrictionsChange = Partial<Omit<DriveRestrictions, "downloadRestriction">> & { downloadRestriction?: Partial<DownloadRestriction> };

/** A shared drive, with the fields a screen asks for of it (DRIVE_FIELDS, its details' more). */
export type SharedDrive = Pick<Drive, "id" | "name" | "createdTime" | "hidden" | "restrictions" | "capabilities"> & Partial<Drive>;

export const DRIVE_FIELDS = "id,name,themeId,colorRgb,backgroundImageLink,createdTime,hidden,restrictions,capabilities,memberCount";
export const THEMES = ["sky", "meadow", "dune", "rose", "slate", "violet", "teal", "sunset"] as const;

export type Settings = {
  startPage: "home" | "my-drive";
  appearance: "light" | "dark" | "system";
  density: "comfortable" | "cozy" | "compact";
  openPdfs: "new-tab" | "preview";
  showWorkspaces: boolean;
  hoverCards: boolean;
  sounds: boolean;
  sharingSuggestions: boolean;
  foldersFirst: boolean;
  notifyBrowser: boolean;
  notifyEmail: boolean;
  notifyDigest: boolean;
  /** What the organization lets the person do (the admin console's settings): the screens offer nothing else. */
  organization: {
    name: string; createFiles: boolean; createDocuments: boolean; sharingSuggestions: boolean; highlightExternalFiles: boolean; offline: boolean; restoreVersions: boolean; viewHistory: boolean;
  };
  /** Whether making Hangul files is offered: null until decided (on once the screens are in Korean). */
  hangulFiles: boolean | null;
  /** Whether the person's views show in files' activity dashboards. */
  viewHistory: boolean;
  /** The installed apps the person uses by default, by ID (files/apps.ts). */
  defaultApps: string[];
};

/** What asks the person's attention on the Activity page: Leafen's inbox resource. */
export type InboxItem = {
  id: string;
  kind: "share" | "accessRequest" | "accessDenied" | "approvalRequest" | "approvalResult" | "comment" | "letter" | "templateRequest" | "templateResult" | "signatureRequest" | "signatureResult";
  /** What a letter is about, in its writer's words. */
  subject?: string;
  /** The request, the approval or the comment it is of. */
  refId?: string;
  /** Whom a request for access asks for, when it isn't who asks. */
  for?: string;
  role: string;
  message: string;
  time: string;
  actor: DriveUser;
  file: DriveFile;
};

/** A change to a file's content, as the page that restores versions lists it. */
export type Change = { time: string; revisionId: string; saveKind: string; file: Pick<DriveFile, "id" | "name" | "mimeType">; user: DriveUser };

/** Who has an item and how, with the fields a screen asks for of it. */
export type Permission = Pick<PermissionRecord, "id" | "type" | "role"> & Partial<PermissionRecord>;

export type Person = { permissionId: string; displayName: string; emailAddress: string };

/** One of the server's groups, as people share with it. */
export type Group = { groupId: string; displayName: string; memberCount?: number };

export type Workspace = { id: string; name: string; hidden: boolean; fileCount: number; fileIds: string[]; modifiedTime: string };

export type About = {
  user: DriveUser;
  rootFolderId: string;
  storageQuota: { usage: string; limit?: string };
  /** The colours a folder may take. */
  folderColorPalette?: string[];
  /**
   * What its administrators call the drive's organization, "" until they name it, whether the person is one of them, who runs the admin
   * console, and whether the person is outside it, a guest.
   */
  leafenOrganization?: { name: string; administrator?: boolean; outside?: boolean };
  /** Whether the person may make shared drives: a guest, or whom the organization doesn't let, may not. */
  canCreateDrives?: boolean;
  /** Whether the person may ask for signatures on PDFs. */
  leafenCanRequestSignatures?: boolean;
};

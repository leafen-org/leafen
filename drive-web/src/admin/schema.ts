// The settings the console shows, in the original's sections — Drive and
// Office's, and the directory's: each setting a group of fields over one of
// Google's setting types, set on an organizational unit or a group and
// inherited below it. A choice may hold fields of its own, which count only
// while it is chosen and are shown, dimmed, while it isn't.
import type { MessageKey } from "../i18n";

export type Values = Record<string, unknown>;

export type Option = { value: string; label: MessageKey; body?: MessageKey; fields?: Field[]; allowlist?: boolean };

/** `needs` is the choice a field rests on: dimmed while another is made, as the original's are. */
type Common = { key: string; body?: MessageKey; when?: (values: Values) => boolean; needs?: { key: string; value: unknown } };
export type Field =
  | (Common & { kind: "radio"; label?: MessageKey; options: Option[] })
  | (Common & { kind: "check"; label: MessageKey; invert?: boolean; fields?: Field[] })
  /** A setting turned on or off by a choice of the two, under its words. */
  | (Common & { kind: "onoff"; label: MessageKey })
  /** An amount of storage, beside whether there is one: off, or on with it. */
  | (Common & { kind: "limit"; amount: string; off: MessageKey; on: MessageKey })
  /** One of the organization's units, the top one's for none. */
  | (Common & { kind: "unit"; label: MessageKey })
  /** One of the organization's custom directories. */
  | (Common & { kind: "custom"; label: MessageKey })
  /** One of the organization's default templates, made of a file. */
  | (Common & { kind: "template"; label: MessageKey })
  /** Target audiences in an order, the first the one taken by default. */
  | (Common & { kind: "audiences" })
  /** Labels put on new files, each with the options its lists start with. */
  | (Common & { kind: "labels" })
  /** The apps installed on the server that use the drive, each trusted, limited or blocked (trustedApps, blockedApps). */
  | (Common & { kind: "apps" });

/** A setting's fields; `onlyOn` is a service's status, which a company group turns on and never off. */
export type Group = { type: string; title: MessageKey; body?: MessageKey; fields: Field[]; onlyOn?: boolean };

/** Whom a section's settings are set on: units and groups, units alone, or the whole organization at once. */
export type Section = {
  id: string; title: MessageKey; body: MessageKey; groups: Group[]; on?: "units" | "whole";
  /** What else the section keeps for the whole organization: the template gallery's categories. */
  also?: "categories";
};

/** The type of Drive and Office's status. */
export const serviceStatus = "drive_and_docs.service_status";

/** The directory's settings (internal/directory). */
export const directorySections: Section[] = [
  {
    id: "sharing", title: "admin.section.sharing", body: "admin.directory.sharingBody", on: "whole",
    groups: [{
      type: "directory.contact_sharing", title: "admin.directory.contacts",
      fields: [{
        kind: "check", key: "enableContactSharing", label: "admin.directory.contactsOn", body: "admin.directory.contactsBody",
        fields: [{
          kind: "radio", key: "sharedAddresses", label: "admin.directory.addresses",
          options: [{ value: "ALL_ADDRESSES", label: "admin.directory.addressesAll" }, { value: "SECONDARY_ADDRESSES_ONLY", label: "admin.directory.addressesOther" },
            { value: "PRIMARY_ADDRESS_ONLY", label: "admin.directory.addressesPrimary" }, { value: "PRIMARY_DOMAIN_ONLY", label: "admin.directory.addressesDomain" }],
        }],
      }],
    }],
  },
  {
    id: "visibility", title: "admin.directory.visibility", body: "admin.directory.visibilityBody", on: "units",
    groups: [{
      type: "directory.visibility", title: "admin.directory.people", body: "admin.directory.peopleBody",
      fields: [{
        kind: "radio", key: "visibility",
        options: [
          { value: "NO_USERS", label: "admin.directory.seeNone", body: "admin.directory.seeNoneBody" },
          { value: "ALL_USERS", label: "admin.directory.seeAll", body: "admin.directory.seeAllBody" },
          { value: "CUSTOM_DIRECTORY", label: "admin.directory.seeCustom", body: "admin.directory.seeCustomBody", fields: [{ kind: "custom", key: "customDirectory", label: "admin.custom.title" }] },
        ],
      }],
    }],
  },
  {
    id: "resourcetypes", title: "admin.directory.resources", body: "admin.directory.resourcesBody",
    groups: [{
      type: "directory.workspace_resource_type_visibility", title: "admin.directory.seen",
      fields: [{ kind: "check", key: "googleGroups", label: "admin.groups", body: "admin.directory.seeGroups" }],
    }],
  },
];

export const sections: Section[] = [
  {
    id: "service", title: "admin.section.service", body: "admin.section.serviceBody",
    groups: [{
      type: serviceStatus, title: "admin.section.service", onlyOn: true,
      fields: [{ kind: "radio", key: "serviceState", options: [{ value: "ENABLED", label: "admin.on" }, { value: "DISABLED", label: "admin.off" }] }],
    }],
  },
  {
    id: "sharing", title: "admin.section.sharing", body: "admin.section.sharingBody",
    groups: [
      {
        type: "drive_and_docs.external_sharing", title: "admin.sharing.title",
        fields: [
          {
            kind: "radio", key: "externalSharingMode", label: "admin.sharing.level", body: "admin.sharing.levelBody",
            options: [
              { value: "DISALLOWED", label: "admin.sharing.off", fields: [{ kind: "check", key: "allowReceivingExternalFiles", label: "admin.sharing.receive" }] },
              {
                value: "ALLOWLISTED_DOMAINS", label: "admin.sharing.allowlisted", allowlist: true,
                fields: [
                  { kind: "check", key: "warnForSharingOutsideAllowlistedDomains", label: "admin.sharing.warnAllowlisted" },
                  { kind: "check", key: "allowReceivingFilesOutsideAllowlistedDomains", label: "admin.sharing.receiveOutside" },
                  { kind: "check", key: "allowNonGoogleInvitesInAllowlistedDomains", label: "admin.sharing.visitorsAllowlisted" },
                ],
              },
              {
                value: "ALLOWED", label: "admin.sharing.on",
                fields: [
                  { kind: "check", key: "warnForExternalSharing", label: "admin.sharing.warn" },
                  { kind: "check", key: "allowNonGoogleInvites", label: "admin.sharing.visitors" },
                ],
              },
            ],
          },
          // Under the three, as the original's: it holds only while sharing outside is on.
          { kind: "check", key: "allowPublishingFiles", label: "admin.sharing.publish", needs: { key: "externalSharingMode", value: "ALLOWED" } },
          {
            kind: "radio", key: "accessCheckerSuggestions", label: "admin.sharing.checker", body: "admin.sharing.checkerBody",
            options: [{ value: "RECIPIENTS_OR_AUDIENCE_OR_PUBLIC", label: "admin.sharing.checkerPublic" }, { value: "RECIPIENTS_OR_AUDIENCE", label: "admin.sharing.checkerAudience" },
              { value: "RECIPIENTS_ONLY", label: "admin.sharing.checkerRecipients" }],
          },
        ],
      },
      {
        type: "drive_and_docs.target_audiences", title: "admin.audiences.title", body: "admin.audiences.offer",
        fields: [{ kind: "audiences", key: "targetAudiences" }],
      },
      {
        type: "drive_and_docs.general_access_default", title: "admin.access.title",
        fields: [{
          kind: "radio", key: "defaultFileAccess", label: "admin.access.body",
          options: [{ value: "PRIVATE_TO_OWNER", label: "admin.access.owner" }, { value: "PRIMARY_AUDIENCE_WITH_LINK", label: "admin.access.organization" },
            { value: "PRIMARY_AUDIENCE_WITH_LINK_OR_SEARCH", label: "admin.access.organizationSearch" }],
        }],
      },
      {
        type: "drive_and_docs.shared_drive_creation", title: "admin.drives.title",
        fields: [
          { kind: "check", key: "allowSharedDriveCreation", label: "admin.drives.prevent", body: "admin.drives.preventBody", invert: true },
          {
            kind: "radio", key: "orgUnitForNewSharedDrives", label: "admin.drives.unit", body: "admin.drives.unitBody",
            options: [{ value: "CREATOR_ORG_UNIT", label: "admin.drives.unitCreator" },
              { value: "CUSTOM_ORG_UNIT", label: "admin.drives.unitCustom", fields: [{ kind: "unit", key: "customOrgUnit", label: "admin.users.unit" }] }],
          },
          { kind: "check", key: "allowManagersToOverrideSettings", label: "admin.drives.override" },
          { kind: "check", key: "allowExternalUserAccess", label: "admin.drives.external", body: "admin.drives.externalBody" },
          { kind: "check", key: "allowNonMemberAccess", label: "admin.drives.nonMembers" },
          {
            kind: "radio", key: "allowedPartiesForDownloadPrintCopy", label: "admin.drives.download",
            options: [{ value: "ALL", label: "admin.drives.downloadAll" }, { value: "EDITORS_ONLY", label: "admin.drives.downloadEditors" },
              { value: "MANAGERS_ONLY", label: "admin.drives.downloadManagers" }],
          },
          { kind: "check", key: "allowContentManagersToShareFolders", label: "admin.drives.folders" },
        ],
      },
      {
        type: "drive_and_docs.sharing_suggestions", title: "admin.suggestions.title",
        fields: [{ kind: "check", key: "enableSharingSuggestions", label: "admin.suggestions.allow", body: "admin.suggestions.body" }],
      },
      {
        type: "drive_and_docs.external_file_warning", title: "admin.external.title",
        fields: [{ kind: "check", key: "highlightingEnabled", label: "admin.external.allow" }],
      },
    ],
  },
  {
    id: "approvals", title: "admin.section.approvals", body: "admin.section.approvalsBody",
    groups: [{
      type: "drive_and_docs.approvals", title: "admin.approvals.title",
      fields: [
        { kind: "onoff", key: "allowApprovalsOnOwnedFiles", label: "admin.approvals.owned", body: "admin.approvals.ownedBody" },
        { kind: "onoff", key: "allowRequestingApprovalsOnOtherFiles", label: "admin.approvals.other", body: "admin.approvals.otherBody" },
      ],
    }],
  },
  {
    id: "migrationsettings", title: "admin.section.migration", body: "admin.section.migrationBody",
    groups: [{
      type: "drive_and_docs.shared_drive_moves", title: "admin.migration.title",
      fields: [{ kind: "check", key: "allowEditorsToMoveFiles", label: "admin.migration.editors", body: "admin.migration.body" }],
    }],
  },
  {
    id: "features", title: "admin.section.features", body: "admin.section.featuresBody",
    groups: [
      {
        type: "drive_and_docs.offline", title: "admin.features.offline",
        fields: [{ kind: "check", key: "allowOfflineAccess", label: "admin.features.offlineAllow", body: "admin.features.offlineBody" }],
      },
      {
        type: "drive_and_docs.drive_sdk", title: "admin.features.sdk",
        fields: [{ kind: "check", key: "enableDriveSdkApiAccess", label: "admin.features.sdkAllow", body: "admin.features.sdkBody" }],
      },
      {
        type: "drive_and_docs.file_creation", title: "admin.features.creation",
        fields: [{
          kind: "check", key: "allowCreatingAndUploadingFiles", label: "admin.features.creationAllow", body: "admin.features.creationBody",
          fields: [{ kind: "check", key: "allowCreatingDocuments", label: "admin.features.documentsAllow", body: "admin.features.documentsBody" }],
        }],
      },
    ],
  },
  {
    id: "templates", title: "admin.section.templates", body: "admin.section.templatesBody", also: "categories",
    groups: [{
      type: "drive_and_docs.default_templates", title: "admin.defaultTemplate.title", body: "admin.defaultTemplate.body",
      fields: [{ kind: "template", key: "presentation", label: "admin.defaultTemplate.presentation" }],
    }, {
      type: "drive_and_docs.templates", title: "admin.templates.title",
      fields: [{
        kind: "check", key: "enableCustomTemplates", label: "admin.templates.enable",
        fields: [{
          kind: "radio", key: "submission", label: "admin.templates.submission",
          options: [{ value: "OPEN", label: "admin.templates.open", body: "admin.templates.openBody" }, { value: "MODERATED", label: "admin.templates.moderated", body: "admin.templates.moderatedBody" },
            { value: "RESTRICTED", label: "admin.templates.restricted", body: "admin.templates.restrictedBody" }],
        }],
      }],
    }],
  },
  {
    id: "activitydashboard", title: "admin.section.dashboard", body: "admin.section.dashboardBody",
    groups: [{
      type: "drive_and_docs.view_history", title: "admin.section.dashboard",
      fields: [
        {
          kind: "radio", key: "viewHistory", label: "admin.dashboard.views", body: "admin.dashboard.viewsBody",
          options: [{ value: "ON", label: "admin.dashboard.on" }, { value: "OFF", label: "admin.off" }],
        },
        {
          kind: "radio", key: "viewHistoryAccess", label: "admin.dashboard.access", body: "admin.dashboard.accessBody",
          options: [{ value: "ON", label: "admin.dashboard.on" }, { value: "OFF", label: "admin.off" }],
        },
      ],
    }],
  },
  {
    id: "esignature", title: "admin.section.signatures", body: "admin.section.signaturesBody",
    groups: [{
      type: "drive_and_docs.esignature", title: "admin.section.signatures",
      fields: [{ kind: "check", key: "allowRequestingSignatures", label: "admin.signatures.allow", body: "admin.signatures.allowBody" }],
    }],
  },
  {
    id: "filerestoration", title: "admin.section.restoration", body: "admin.section.restorationBody",
    groups: [{
      type: "drive_and_docs.file_restoration", title: "admin.section.restoration",
      fields: [{ kind: "check", key: "allowVersionRestore", label: "admin.restoration.allow", body: "admin.restoration.body" }],
    }],
  },
];

/** The storage limits, a page of the storage's own. */
export const storageSection: Section = {
  id: "storagesettings", title: "admin.storage.settings", body: "admin.section.storageBody",
  groups: [
    {
      type: "drive_and_docs.user_storage_limit", title: "admin.storage.user", body: "admin.storage.userBody",
      fields: [{ kind: "limit", key: "limitEnabled", amount: "limitBytes", off: "admin.storage.userOff", on: "admin.storage.userOn" }],
    },
    {
      type: "drive_and_docs.shared_drive_storage_limit", title: "admin.storage.drive", body: "admin.storage.driveBody",
      fields: [{ kind: "limit", key: "limitEnabled", amount: "limitBytes", off: "admin.storage.driveOff", on: "admin.storage.driveOn" }],
    },
  ],
};

/** Default classification: the labels a unit's or a group's new files get (labels/DefaultLabels.tsx). */
export const classification: Section = {
  id: "classification", title: "admin.classification.title", body: "admin.classification.about",
  groups: [{
    type: "drive_and_docs.default_classification", title: "admin.classification.labels", body: "admin.classification.body",
    fields: [{ kind: "labels", key: "labels" }],
  }],
};

/** API controls, as the original's under Security: which installed apps reach the drive as their people (AppsField.tsx). */
export const apiControls: Section = {
  id: "apicontrols", title: "admin.apps.title", body: "admin.apps.about",
  groups: [{
    type: "drive_and_docs.app_access", title: "admin.apps.access", body: "admin.apps.accessBody",
    fields: [
      {
        kind: "radio", key: "driveAccess", label: "admin.apps.drive",
        options: [{ value: "UNRESTRICTED", label: "admin.apps.unrestricted", body: "admin.apps.unrestrictedBody" }, { value: "RESTRICTED", label: "admin.apps.restricted", body: "admin.apps.restrictedBody" }],
      },
      { kind: "apps", key: "apps" },
    ],
  }],
};

/** Takeout, as the original's under Data: whether people export all they keep in My Drive at once. */
export const takeout: Section = {
  id: "takeout", title: "admin.takeout.title", body: "admin.takeout.about",
  groups: [{
    type: "drive_and_docs.user_takeout", title: "admin.takeout.access", body: "admin.takeout.accessBody",
    fields: [{ kind: "radio", key: "takeoutStatus", label: "admin.takeout.permission", options: [{ value: "ENABLED", label: "admin.takeout.allow" }, { value: "DISABLED", label: "admin.takeout.deny" }] }],
  }],
};

/** Every section, each with where it opens. */
export const everySection: { section: Section; path: string }[] = [
  ...sections.map((section) => ({ section, path: `managedsettings/${section.id}` })),
  { section: storageSection, path: "storage/settings" },
  { section: classification, path: "dc/classification" },
  { section: apiControls, path: "security/apicontrols" },
  { section: takeout, path: "data/takeout" },
  ...directorySections.map((section) => ({ section, path: `directorysettings/${section.id}` })),
];

/** A field and all its options and it hold, in order. */
export function fieldsWithin(fields: Field[]): Field[] {
  return fields.flatMap((field) => [field, ...fieldsWithin(field.kind === "radio" ? field.options.flatMap((option) => option.fields ?? []) : field.kind === "check" ? field.fields ?? [] : [])]);
}

/** Whether a setting's fields say all they must: a limit that is on has an amount, a custom directory is chosen where one is asked for. */
export function complete(fields: Field[], values: Values): boolean {
  return fields.every((field) => {
    if (field.kind === "limit") return !values[field.key] || Number(values[field.amount]) > 0;
    if (field.kind === "custom") return Boolean(values[field.key]);
    if (field.kind === "radio") return complete(field.options.find((option) => option.value === values[field.key])?.fields ?? [], values);
    return field.kind !== "check" || !values[field.key] || complete(field.fields ?? [], values);
  });
}

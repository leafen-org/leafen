import { errorField } from "@/lib/errorField";
import { organizationErrorCodes, type OrganizationSharingSecurityPolicy } from "@/organizationWire.generated";

type Change = Partial<OrganizationSharingSecurityPolicy>;

// Each setting's values from the strictest to the loosest. Two on one step are neither the stricter.
const LOOSER_BY: Partial<Record<keyof OrganizationSharingSecurityPolicy, readonly (readonly unknown[])[]>> = {
  publicWebSharing: [[false], [true]],
  externalEmailSharing: [[false], [true]],
  guestAccess: [[false], [true]],
  exports: [[false], [true]],
  crossWorkspaceCopies: [[false], [true]],
  pageAccessRequests: [[false], [true]],
  guestInviteRequests: [[false], [true]],
  pendingGuestPrivatePages: [[false], [true]],
  restrictedPrivatePages: [[false], [true]],
  viewLinks: [[false], [true]],
  viewLinkWithoutSecret: [[false], [true]],
  viewLinkSingleUseOnly: [[true], [false]],
  userHtml: [[false], [true]],
  guestInvites: [["owners"], ["members"]],
  memberAdds: [["owners"], ["approval"]],
  membershipRequests: [["none"], ["guests", "non_guests"], ["all"]],
  restrictedTeamspaceAdds: [["owners"], ["teamspace_owners"], ["members"]],
  restrictedPageAdds: [["owners"], ["approval"], ["members"]],
};

const keysOf = (change: Change) => Object.keys(change) as (keyof OrganizationSharingSecurityPolicy)[];

/** Whether the change only makes the organization's security stricter than `policy` is. */
export function tightensSharingSecurity(policy: OrganizationSharingSecurityPolicy, change: Change) {
  return keysOf(change).every((key) => {
    if (key === "viewLinkMaxSeconds") return Number(change[key]) <= policy[key];
    const steps = LOOSER_BY[key];
    const step = (value: unknown) => steps?.findIndex((values) => values.includes(value)) ?? -1;
    const from = step(policy[key]), to = step(change[key]);
    return from >= 0 && to >= 0 && (policy[key] === change[key] || to < from);
  });
}

/** The policy as saved, and whether the change was made here, was made elsewhere first, or wasn't made over another's. */
export type SharingSecurityTurn = { policy: OrganizationSharingSecurityPolicy; made: "here" | "elsewhere" | "no" };

// How many times a change goes again over another's that came first.
const TURNS = 3;

/**
 * Saves a change of the sharing and security policy made on `policy`, which
 * another administrator, or another window, may have changed since it was read:
 * the server refuses one made on an old version. Refused so, the policy is
 * read again. What is as asked there already stays; a change of a setting
 * nobody touched meanwhile that only makes it stricter goes again over the
 * other's. Any other isn't sent by itself: loosened over a rule the person
 * hasn't seen, or a setting another just set, it waits for their next press on
 * what is saved now.
 */
export async function saveSharingSecurityChange({ policy, change, read, write }: {
  policy: OrganizationSharingSecurityPolicy;
  change: Change;
  read: () => Promise<OrganizationSharingSecurityPolicy>;
  write: (on: OrganizationSharingSecurityPolicy, change: Change) => Promise<OrganizationSharingSecurityPolicy>;
}): Promise<SharingSecurityTurn> {
  let on = policy;
  for (let turn = 1; ; turn += 1) {
    try {
      return { policy: await write(on, change), made: "here" };
    } catch (error) {
      if (errorField(error, "code") !== organizationErrorCodes.sharingSecurityConflict) throw error;
      const now = await read();
      if (keysOf(change).every((key) => now[key] === change[key])) return { policy: now, made: "elsewhere" };
      const untouched = keysOf(change).every((key) => now[key] === policy[key]);
      if (!untouched || !tightensSharingSecurity(now, change) || turn === TURNS) return { policy: now, made: "no" };
      on = now;
    }
  }
}

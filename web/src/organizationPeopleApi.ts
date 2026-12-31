import type { Session } from "./types";
import {
  organizationOperations,
  type OrganizationPeopleResponse,
} from "./organizationWire.generated";
import type {
  OrganizationPeopleSearchInput,
  OrganizationPeopleSearchResult,
  OrganizationPeopleSearchTransportOptions,
} from "./lib/organizationPeopleSearch";
import { createOrganizationPeopleSearchTransport, INVITED_PERSON_STATUS } from "./lib/organizationPeopleSearch";
import { addLookedUpPeople, askForPeopleFound, directoryPeopleCount } from "./lib/peopleDirectory";

type Request = <T>(
  path: string,
  init?: RequestInit,
  session?: Session | null,
) => Promise<T>;

export function createOrganizationPeopleApi(request: Request) {
  const transports = new WeakMap<Session, ReturnType<typeof createOrganizationPeopleSearchTransport>>();

  function transportFor(session: Session) {
    const existing = transports.get(session);
    if (existing) return existing;
    const transport = createOrganizationPeopleSearchTransport(async (input, options) => {
      // The people come by name in the order the reader's language reads
      // names, the language the screen is in (<html lang> follows it).
      const locale = typeof document === "undefined" ? "" : document.documentElement.lang;
      const query = new URLSearchParams({
        q: input.query?.trim().toLowerCase() ?? "",
        limit: String(input.limit ?? 8),
        ...(locale ? { locale } : {}),
        ...(input.peopleOnly ? { kind: "people" } : {}),
        ...(input.workspaceId ? { workspace: input.workspaceId } : {}),
        ...(input.invitees ? { invitees: "1" } : {}),
      });
      const response = await request<OrganizationPeopleResponse>(
        `${organizationOperations.searchPeople.path.replace(
          "{organizationId}",
          encodeURIComponent(input.organizationId),
        )}?${query}`,
        { method: organizationOperations.searchPeople.method, signal: options.signal },
        session,
      );
      // Someone invited is named and pictured by the address wherever a value
      // or mention picked from the list names them.
      const invited = response.people.filter((person) => (person.status as string) === INVITED_PERSON_STATUS);
      if (invited.length) {
        addLookedUpPeople(directoryPeopleCount() + invited.length,
          invited.map((person) => ({ userId: person.userId, email: person.email, invitee: true })));
      }
      askForPeopleFound(response.people.map((person) => person.userId));
      return {
        organizationId: response.organizationId,
        query: response.query,
        limit: response.limit,
        people: response.people.map((person) => ({
          userId: person.userId,
          displayName: person.displayName,
          email: person.email,
          avatar: person.avatar,
          organizationRole: person.organizationRole,
          status: person.status,
          revision: person.revision,
          workspaceMemberships: [],
          pendingInvitations: [],
        })),
      };
    });
    transports.set(session, transport);
    return transport;
  }

  return {
    searchOrganizationPeople(
      session: Session,
      input: OrganizationPeopleSearchInput,
      options: OrganizationPeopleSearchTransportOptions = {},
    ): Promise<OrganizationPeopleSearchResult> {
      return transportFor(session)(input, options);
    },
  };
}

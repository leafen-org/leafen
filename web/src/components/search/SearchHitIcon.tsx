import { PageIconGlyph, PeopleDatabaseIcon } from "@/components/page/PageIcon";
import { BUILT_IN_ICON_SHARE, builtInIcon } from "@/components/page/nativeIcons";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { directoryPeople, LEAFEN_SYSTEM_USER_ID, personName } from "@/lib/peopleDirectory";
import type { Page } from "@/types";
import { peopleDatabaseHit } from "./searchPeopleHits";

/**
 * A search result's icon, People's drawn as the search draws it: People's
 * database its own icon, a person in a ring in gray, 19.2px in the 20px slot
 * (PeopleDatabaseIcon), a person of People their picture or, without one,
 * their letter on a 20px circle (PersonAvatar, an 11px letter); any other
 * page its own icon, a built-in one 19.2 in the slot (19.19, 0.41 in), an
 * emoji at the slot's 14px (SearchDialog.module.css).
 */
export function SearchHitIcon({ page, row }: { page: Page; row?: unknown }) {
  if (peopleDatabaseHit(page)) return <PeopleDatabaseIcon pixels={19.2} />;
  if (row && page.createdBy === LEAFEN_SYSTEM_USER_ID) {
    // A person's row is named for them; the one person of that name gives their picture.
    const title = page.title.trim();
    const named = directoryPeople().filter((person) => personName(person.userId).trim() === title);
    return <PersonAvatar userId={named.length === 1 ? named[0]!.userId : undefined} name={title} size={20} />;
  }
  return <PageIconGlyph page={page} size={builtInIcon(page) ? 20 * BUILT_IN_ICON_SHARE : 18} />;
}

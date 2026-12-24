// A huddle's words that name its conversation — "Huddle in #plans", beginning
// one there — as the screen draws them: a private channel's lock in the "#"'s
// place (channelMark.tsx).
import { AT, ChannelWordsOf } from "../channelMark";
import type { HuddlePlace } from "./place";

/** words says them of a place, as huddleTitle and huddleStartWords do. */
export function PlaceTitle({ place, words }: { place: HuddlePlace | null; words: (place: HuddlePlace | null) => string }) {
  return place?.channel ? <ChannelWordsOf id={place.id} said={words({ ...place, name: AT })} name={place.name} /> : words(place);
}

import { Fragment, type ReactNode } from "react";
import { Trans, useTranslation } from "react-i18next";
import type { CommentActorProfile } from "@/commentWire.generated";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import type { NativeComment } from "@/lib/commentService";
import { koreanActorSubject } from "@/lib/koreanParticles";
import { followed } from "../../../../shared-web/src/koreanParticles";
import { personIsBot, personLabel, unknownPersonLabel } from "@/lib/peopleDirectory";
import styles from "./ReactedHead.module.css";
import { listed } from "@/lib/sentenceGap";
import { languageIntlLocale } from "@/lib/i18n";
import { ownWords } from "@/lib/textDirection";

/*
 * The head of a thread holding only a reaction: it names and pictures those
 * who react on it now, not who began it.
 */

type Profiles = Readonly<Record<string, CommentActorProfile>>;

/** Those who react on the thread now, each once, in the order its chips list them. */
export function reactionThreadPeople(comment: Pick<NativeComment, "authorId" | "reactions">) {
  const people = [...new Set(comment.reactions.flatMap((reaction) => reaction.userIds))];
  // Between its last reaction being taken back and the thread going, its author's.
  return people.length ? people : [comment.authorId];
}

function reactorName(id: string, profiles: Profiles) {
  return profiles[id]?.displayName?.trim() || personLabel(id);
}

/** Their names together, for the thread's spoken name. */
export function reactionThreadNames(people: readonly string[], profiles: Profiles) {
  return listed(people.map((id) => reactorName(id, profiles)));
}

/** One picture, or the first two's stacked, the first in front. */
export function ReactionThreadFaces({ people, actorProfiles, className }: {
  people: readonly string[];
  actorProfiles: Profiles;
  className: string;
}) {
  const face = (id: string, faceClass: string, size: number) => (
    <PersonAvatar className={faceClass} userId={id} avatar={actorProfiles[id]?.avatar} name={reactorName(id, actorProfiles)} size={size} />
  );
  if (people.length < 2) return face(people[0], className, 24);
  return <span className={styles.faces} data-reaction-faces>{face(people[1], styles.back, 20)}{face(people[0], styles.front, 20)}</span>;
}

type Named = { id: string; name: string; kind: "reader" | "person" | "unnamed" | "service" };

// Korean's "and" after each: "나와", "〈name〉님과", "알 수 없는 사용자와",
// and the one that fits after a connection's name, as its particles go (koreanParticles).
const KOREAN_AND = { reader: "와", person: "과", unnamed: "와", service: "와(과)" } as const;

/** Names with what goes between them: Korean's "and" between two and commas between more, else the language's own. */
function joinedNames(items: readonly Named[], language: string): ReactNode[] {
  const name = (item: Named) => item.id ? <span data-person-card={item.id} {...ownWords()}>{item.name}</span> : item.name;
  if (language.startsWith("ko")) {
    return items.map((item, index) => {
      const last = index === items.length - 1;
      // The last one's "님" is in the subject after the names.
      const honorific = item.kind === "person" && !last ? "님" : "";
      const joiner = last ? "" : items.length === 2 ? `${followed(KOREAN_AND[item.kind], item.name)} ` : ", ";
      return <Fragment key={item.id || "reader"}>{name(item)}{honorific}{joiner}</Fragment>;
    });
  }
  return new Intl.ListFormat(languageIntlLocale(language), { type: "conjunction" }).formatToParts(items.map((_, index) => String(index)))
    .map((part, index) => part.type === "element"
      ? <Fragment key={index}>{name(items[Number(part.value)])}</Fragment> : part.value);
}

/**
 * Who reacted, the reader first: "You reacted", "〈name〉 reacted", "You and
 * 〈name〉 reacted". Korean takes its subject as its update lines name their
 * actor: "내가 반응함", "〈name〉님이 반응함", "나와 〈name〉님이 반응함".
 */
export function ReactionThreadWords({ people, userId, actorProfiles }: {
  people: readonly string[];
  userId: string;
  actorProfiles: Profiles;
}) {
  const { t, i18n } = useTranslation(["commentsPanel", "peopleDirectory"]);
  const self = people.includes(userId);
  const others: Named[] = people.filter((id) => id !== userId).map((id) => {
    const name = reactorName(id, actorProfiles);
    return { id, name, kind: personIsBot(id) ? "service" : name === unknownPersonLabel() ? "unnamed" : "person" };
  });
  if (self && others.length === 0) {
    return <Trans t={t} i18nKey="commentsPanel:card.reactedSelf" components={{ name: <b /> }} />;
  }
  const items: Named[] = self ? [{ id: "", name: t("peopleDirectory:you"), kind: "reader" }, ...others] : others;
  const subject = i18n.language.startsWith("ko") ? koreanActorSubject(items[items.length - 1].kind, items[items.length - 1].name) : "";
  return <Trans t={t} i18nKey="commentsPanel:card.reactedBy" count={items.length} values={{ subject }} components={{ names: items.length === 1
    ? <b data-person-card={items[0].id}>{items[0].name}</b>
    : <b>{joinedNames(items, i18n.language)}</b> }} />;
}

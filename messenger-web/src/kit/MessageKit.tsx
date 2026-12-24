// What an app put in a message: its blocks, and its attachments — older cards,
// with their words, fields, picture and color.
import { KitContext, useKit } from "./context";
import { Blocks } from "./Blocks";
import { blocksOf, type Block } from "./model";
import { useKitState, type At } from "./useKitState";
import { MrkdwnText } from "../MessageText";
import { Picture } from "../OutsidePicture";
import { linkTyped } from "../typedLinks";
import { linkTarget } from "../mrkdwn";

export type Card = {
  id?: number;
  color?: string;
  pretext?: string;
  author_name?: string;
  author_link?: string;
  author_icon?: string;
  title?: string;
  title_link?: string;
  text?: string;
  fields?: { title?: string; value?: string; short?: boolean }[];
  image_url?: string;
  thumb_url?: string;
  footer?: string;
  footer_icon?: string;
  ts?: number | string;
  blocks?: Block[];
};

/** An app's own attachments among a message's: not what it forwards, nor
 * its code channels' cards (CodeChannelCard.tsx), nor its links' previews — but a link an app unfurled into blocks, which it
 * draws as any attachment of its (unfurledInto). */
export function cardsOf(attachments: unknown): Card[] | undefined {
  const own = (Array.isArray(attachments) ? attachments : []).filter((one) => one && typeof one === "object" && !one.is_share && !one.is_msg_unfurl
    && !one.is_contact && !one.shared_section && !one.agent_channel_unfurl && (!one.from_url || unfurledInto(one)));
  return own.length ? (own as Card[]) : undefined;
}

export function MessageKit(props: { channel: string; ts: string; ephemeral?: boolean; blocks: unknown; cards?: Card[]; language: string }) {
  const at: At = props.ephemeral ? { ephemeral: props.ts } : { channel: props.channel, ts: props.ts };
  const inside = [...blocksOf(props.blocks), ...(props.cards ?? []).flatMap((card) => blocksOf(card.blocks))];
  const { kit } = useKitState({ at, blocks: inside.length ? inside : undefined });
  if (!kit) return null;
  return (
    <KitContext.Provider value={{ ...kit, channel: props.channel }}>
      {blocksOf(props.blocks).length > 0 && <Blocks blocks={props.blocks} />}
      {props.cards?.map((card, index) => <CardView key={card.id ?? index} card={card} language={props.language} />)}
    </KitContext.Provider>
  );
}

const COLORS: Record<string, string> = { good: "var(--m-kit-good)", warning: "var(--m-kit-warning)", danger: "var(--m-danger)" };
const colorOf = (given?: string) => (given ? (COLORS[given] ?? (/^#?[0-9a-f]{3,6}$/i.test(given) ? `#${given.replace("#", "")}` : undefined)) : undefined);

function CardView({ card, language }: { card: Card; language: string }) {
  const { names, me } = useKit();
  const words = (text?: string) => text && <MrkdwnText text={linkTyped(text)} names={names} me={me} />;
  const linked = (text: string, link?: string) => {
    const target = link ? linkTarget(link) : undefined;
    return target ? <a href={target} target="_blank" rel="noreferrer noopener">{text}</a> : text;
  };
  const at = Number(card.ts);
  return (
    <div className="m-kit-attached">
      {card.pretext && <div className="m-kit-words">{words(card.pretext)}</div>}
      <div className="m-kit-card" style={{ borderInlineStartColor: colorOf(card.color) }}>
        {card.blocks ? (
          <Blocks blocks={card.blocks} />
        ) : (
          <>
            <div className="m-kit-card-main">
              {card.author_name && <div className="m-kit-author">{card.author_icon && <Picture address={card.author_icon} alt="" />}{linked(card.author_name, card.author_link)}</div>}
              {card.title && <strong>{linked(card.title, card.title_link)}</strong>}
              {card.text && <div className="m-kit-words">{words(card.text)}</div>}
              {card.fields && <div className="m-kit-fields">{card.fields.map((field,
                index) => <div key={index} className={field.short ? undefined : "m-kit-wide"}><strong>{field.title}</strong><div>{words(field.value)}</div></div>)}</div>}
              {card.image_url && <Picture className="m-kit-card-picture" address={card.image_url} alt="" loading="lazy" roomy />}
              {(card.footer || at > 0) && (
                <small className="m-dim m-kit-footer">
                  {card.footer_icon && <Picture address={card.footer_icon} alt="" />}
                  {[card.footer, at > 0 ? new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(at * 1000)) : ""].filter(Boolean).join(" | ")}
                </small>
              )}
            </div>
            {card.thumb_url && <Picture className="m-kit-thumb" address={card.thumb_url} alt="" loading="lazy" />}
          </>
        )}
      </div>
    </div>
  );
}

/** Whether an attachment is a link an app unfurled into its own blocks (chat.unfurl): no page's preview, the app's card. */
export const unfurledInto = (one: Record<string, unknown>) => one.is_app_unfurl === true && !one.entity && Array.isArray(one.blocks) && one.blocks.length > 0;

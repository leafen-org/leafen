// The groups of emoji, where a service offers them all (icons.tsx has the rule they are drawn by): faces are EmojiIcon,
// symbols CheckCircleIcon, as beside the pages' own.
import { Airplane, Carrot, Flag, HandWaving, Leaf, Lightbulb, SoccerBall } from "@phosphor-icons/react";
import { draw, type LeafenIcon } from "./iconRule";

/** People, a hand waving. */
export const WavingIcon: LeafenIcon = (props) => draw(HandWaving, "waving", props);
/** Animals and nature, a leaf. */
export const LeafIcon: LeafenIcon = (props) => draw(Leaf, "leaf", props);
/** Food and drink, a carrot. */
export const FoodIcon: LeafenIcon = (props) => draw(Carrot, "food", props);
/** Travel and places, an airplane. */
export const TravelIcon: LeafenIcon = (props) => draw(Airplane, "travel", props);
/** Activities and events, a ball. */
export const BallIcon: LeafenIcon = (props) => draw(SoccerBall, "ball", props);
/** Objects, a light bulb. */
export const BulbIcon: LeafenIcon = (props) => draw(Lightbulb, "bulb", props);
/** Flags. */
export const FlagIcon: LeafenIcon = (props) => draw(Flag, "flag", props);

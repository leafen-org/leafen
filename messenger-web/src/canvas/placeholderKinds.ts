// What a placeholder in a canvas may keep a place for, in the order its menu
// lists them, each with its mark and its words: what it is called, and what
// pressing it does. A person's, a canvas's and a list's is given a title as it
// is put in, for whoever fills it to know which is meant.
import * as I from "../icons";
import type { Word } from "../words";

export const PLACES = [
  { kind: "profile", word: "profile", Icon: I.Person, title: "profile", about: "placeProfileAbout", titled: true },
  { kind: "workflow", word: "wfWorkflowWord", Icon: I.Play, title: "placeWorkflow", about: "placeWorkflowAbout" },
  { kind: "canvas", word: "canvas", Icon: I.Canvas, title: "canvas", about: "placeCanvasAbout", titled: true },
  { kind: "image", word: "image", Icon: I.Picture, title: "placeImage", about: "placeImageAbout" },
  { kind: "file", word: "fileWord", Icon: I.Files, title: "placeFile", about: "placeFileAbout" },
  { kind: "link", word: "link", Icon: I.LinkIcon, title: "addLink" },
  { kind: "video", word: "clipVideo", Icon: I.Video, title: "placeVideo", about: "placeVideoAbout" },
  { kind: "audio", word: "clipAudio", Icon: I.Mic, title: "placeAudio", about: "placeAudioAbout" },
  { kind: "list", word: "listWord", Icon: I.ListTable, title: "listWord", about: "placeListAbout", titled: true },
] as const satisfies readonly { kind: string; word: Word; Icon: typeof I.Plus; title: Word; about?: Word; titled?: boolean }[];

export type PlaceKind = (typeof PLACES)[number]["kind"];

/** A placeholder's kind, a file's for one this screen doesn't know. */
export const placeOf = (kind: unknown) => PLACES.find((one) => one.kind === kind) ?? PLACES[4];

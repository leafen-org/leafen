// What a workflow's builder knows of the workspace: its people and channels,
// the lists and canvases one may open — found as their names are typed, and
// the ones its steps name by their own —, and the columns of the lists its
// steps name, read once each.
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { channelChoice } from "../channelMark";
import { callMethod } from "../api";
import type { FileInfoAnswer } from "../filesWire.generated";
import type { Choice } from "../PeoplePicker";
import { readFiles, type Filed } from "../readFiles";
import { enabledGroups } from "../usergroups";
import type { Words } from "../words";
import type { Columns, Definition, Step } from "./model";

export type ListColumn = Columns[string][number] & { options?: { choices?: { value: string; label: string }[] }; is_primary_column?: boolean };
export type Known = {
  t: Words;
  language: string;
  names: Record<string, string>;
  people: Choice[];
  channels: Choice[];
  groups: Choice[];
  // The lists or canvases whose names hold words (a page of them), and the
  // name of one already known — asked of the server once, if not.
  findFiles: (kind: "list" | "canvas", words: string) => Promise<Filed[]>;
  fileTitles: Record<string, string>;
  wantFile: (id: string) => void;
  columns: Record<string, ListColumn[]>;
  // Reads a list's columns, once.
  wantList: (id: string) => void;
};

const Context = createContext<Known | null>(null);
export const useKnown = () => useContext(Context)!;

const listsOf = (definition: Definition): string[] => {
  const found = new Set<string>(definition.trigger.list ? [definition.trigger.list] : []);
  const walk = (steps: Step[]) => {
    for (const step of steps) {
      const list = step.inputs?.list;
      if (typeof list === "string" && /^F[A-Z0-9]+$/.test(list)) found.add(list);
      for (const branch of step.branches ?? []) walk(branch.steps ?? []);
      walk(step.steps ?? []);
    }
  };
  walk(definition.steps);
  return [...found];
};

export function KnownHere(props: {
  t: Words;
  language: string;
  people: { id: string; name: string }[];
  names: Record<string, string>;
  // A channel's workspace said after it when another goes by its name.
  channels: { id: string; name: string; placeName?: string }[];
  definition: Definition;
  children: ReactNode;
}) {
  const { t, names } = props;
  const [fileTitles, setFileTitles] = useState<Record<string, string>>({});
  const askedFiles = useRef(new Set<string>());
  const findFiles = useCallback(async (kind: "list" | "canvas", words: string) => {
    const got = await readFiles({ types: kind, ...(words.trim() ? { query: words.trim() } : {}) }, "");
    if ("why" in got) return [];
    setFileTitles((now) => ({ ...now, ...Object.fromEntries(got.items.map((one) => [one.id, one.title])) }));
    return got.items;
  }, []);
  const wantFile = useCallback((id: string) => {
    if (!/^F[A-Z0-9]+$/.test(id) || askedFiles.current.has(id)) return;
    askedFiles.current.add(id);
    void callMethod("files.info", { file: id }).then((answer) => {
      const file = (answer as Partial<FileInfoAnswer>).file;
      if (answer.ok && file) setFileTitles((now) => ({ ...now, [id]: file.title || file.name || "" }));
      else askedFiles.current.delete(id);
    });
  }, []);
  const [columns, setColumns] = useState<Record<string, ListColumn[]>>({});
  const asked = useRef(new Set<string>());
  const wantList = useCallback((id: string) => {
    if (!id || asked.current.has(id)) return;
    asked.current.add(id);
    void callMethod("slackLists.info", { list_id: id }).then((answer) => {
      if (!answer.ok) return void asked.current.delete(id);
      const schema = answer.list.list_metadata.schema;
      setColumns((now) => ({ ...now, [id]: schema }));
    });
  }, []);
  const named = listsOf(props.definition).join(",");
  useEffect(() => named.split(",").forEach(wantList), [named]);
  const known = useMemo<Known>(() => ({
    t,
    language: props.language,
    names,
    people: [...props.people].sort((a, b) => a.name.localeCompare(b.name)),
    channels: props.channels.map(({ placeName, ...one }) => ({ ...channelChoice(one), place: placeName })),
    groups: enabledGroups().map(({ id, handle }) => ({ id, name: `@${handle}` })),
    findFiles,
    fileTitles,
    wantFile,
    columns,
    wantList,
  }), [t, props.language, names, props.people, props.channels, findFiles, fileTitles, wantFile, columns]);
  return <Context.Provider value={known}>{props.children}</Context.Provider>;
}

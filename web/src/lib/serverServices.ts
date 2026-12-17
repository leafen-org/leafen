import { useSyncExternalStore } from "react";
import { fetchRuntimeConfig, subscribeRuntimeConfig } from "./runtimeConfigService";

// The services beside the documents that answer on this server now, as its
// runtime settings name them ("drive", "office", "messenger"): what leads to
// one shows only while it answers. Read once for the page and again with the
// settings, every reader drawing from the same list. Settings the server has
// already answered are taken at once, so a screen drawn after them draws its
// services in its first frame rather than without them first.

let answering: readonly string[] = [];
// Whether the server's list has been read at all: before, none answering is a guess.
let known = false;
let asked = false;
const listeners = new Set<() => void>();

function keep(services: readonly string[] | undefined) {
  const next = services ?? [];
  const same = known && next.length === answering.length && next.every((name, index) => name === answering[index]);
  known = true;
  if (same) return;
  answering = next;
  for (const listener of [...listeners]) listener();
}

function current(): readonly string[] {
  if (!known) {
    const loaded = fetchRuntimeConfig.loaded();
    if (loaded) {
      answering = loaded.services ?? [];
      known = true;
    }
  }
  return answering;
}

function subscribe(listener: () => void) {
  if (!asked) {
    asked = true;
    void fetchRuntimeConfig().then((result) => keep(result.config.services));
    subscribeRuntimeConfig((config) => keep(config.services));
  }
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** Whether the service of this name answers on the server now. */
export function useServiceAnswers(name: string): boolean {
  return useSyncExternalStore(subscribe, () => current().includes(name), () => false);
}

/** Whether any service beside the documents answers on the server now. */
export function useSomeServiceAnswers(): boolean {
  return useSyncExternalStore(subscribe, () => current().length > 0, () => false);
}

const none: readonly string[] = [];

/** The services beside the documents that answer on the server now, by name. */
export function useAnsweringServices(): readonly string[] {
  return useSyncExternalStore(subscribe, current, () => none);
}

/** The same, or null while the server's list hasn't been read yet — for what would say something wrong meanwhile. */
export function useKnownServices(): readonly string[] | null {
  return useSyncExternalStore(subscribe, () => {
    const services = current();
    return known ? services : null;
  }, () => null);
}

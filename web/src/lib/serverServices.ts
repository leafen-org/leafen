import { useSyncExternalStore } from "react";
import { fetchRuntimeConfig, keptRuntimeConfig, subscribeRuntimeConfig } from "./runtimeConfigService";
import { serverOrigin } from "./serverOrigin";

// The services beside the documents that answer on this server now, as its
// runtime settings name them ("drive", "office", "messenger"): what leads to
// one shows only while it answers. Read once for the page and again with the
// settings, every reader drawing from the same list. Settings the server has
// already answered are taken at once, so a screen drawn after them draws its
// services in its first frame rather than without them first.

let answering: readonly string[] = [];
// Those the server's administrators turned off (runtime settings' servicesOff): offered nowhere, not even as coming.
let turnedOff: readonly string[] = [];
// Whether the server's list has been read at all: before, none answering is a guess.
let known = false;
let asked = false;
const listeners = new Set<() => void>();

function keep(services: readonly string[] | undefined, off: readonly string[] | undefined) {
  const next = services ?? [];
  const nextOff = off ?? [];
  const same = known && next.length === answering.length && next.every((name, index) => name === answering[index])
    && nextOff.length === turnedOff.length && nextOff.every((name, index) => name === turnedOff[index]);
  known = true;
  if (same) return;
  answering = next;
  turnedOff = nextOff;
  for (const listener of [...listeners]) listener();
}

function current(): readonly string[] {
  if (!known) {
    const loaded = fetchRuntimeConfig.loaded();
    if (loaded) {
      answering = loaded.services ?? [];
      turnedOff = loaded.servicesOff ?? [];
      known = true;
    }
  }
  return answering;
}

function subscribe(listener: () => void) {
  if (!asked) {
    asked = true;
    void fetchRuntimeConfig().then((result) => keep(result.config.services, result.config.servicesOff));
    subscribeRuntimeConfig((config) => keep(config.services, config.servicesOff));
  }
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

// What the active server last said here of its services, which the start screen's first picture is drawn with: its
// places stand where they will be rather than come one after another. Nothing else goes by it.
let lastSaid: { from: string; services: readonly string[] | null; off: readonly string[] } | null = null;
function lastHere() {
  const from = serverOrigin();
  if (lastSaid?.from !== from) {
    const kept = keptRuntimeConfig();
    lastSaid = { from, services: kept?.services ?? null, off: kept?.servicesOff ?? [] };
  }
  return lastSaid;
}

/** Whether the service of this name answers on the server now. */
export function useServiceAnswers(name: string): boolean {
  return useSyncExternalStore(subscribe, () => current().includes(name), () => false);
}

/** Whether the server's administrators turned the service of this name off for everyone, as the start screen draws it (useKnownServices). */
export function useServiceTurnedOff(name: string): boolean {
  return useSyncExternalStore(subscribe, () => {
    // Read with the list, from settings already answered too (current).
    current();
    return (known ? turnedOff : lastHere().off).includes(name);
  }, () => false);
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

/**
 * The same for the start screen's places: till the server's list has been
 * read, those it last said here, and null where nothing is known of it, which
 * would have the screen say something wrong meanwhile.
 */
export function useKnownServices(): readonly string[] | null {
  return useSyncExternalStore(subscribe, () => {
    const services = current();
    return known ? services : lastHere().services;
  }, () => null);
}

import { useSyncExternalStore } from "react";
import type { Entry } from "./components/ReplyCard";

// The Home chat lives here rather than in the Home component, so it
// survives switching to Inventory or Today and back (and with it the Undo
// button on a card just saved). It is memory only: a reload starts a fresh
// chat, and all shop data stays on the server.

// maxEntries: Home shows the last 5 exchanges.
const maxEntries = 5;

let entries: Entry[] = [];
let nextId = 1;
const listeners = new Set<() => void>();

function emit() {
  listeners.forEach((l) => l());
}

export function newEntryId(): number {
  return nextId++;
}

/** Applies a change to the chat, keeping only the last maxEntries. */
export function updateEntries(change: (prev: Entry[]) => Entry[]): void {
  entries = change(entries).slice(-maxEntries);
  emit();
}

/** Updates one entry, if it is still in the chat. */
export function patchEntry(id: number, change: Partial<Entry>): void {
  updateEntries((prev) => prev.map((e) => (e.id === id ? { ...e, ...change } : e)));
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useEntries(): Entry[] {
  return useSyncExternalStore(subscribe, () => entries);
}

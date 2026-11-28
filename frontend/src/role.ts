import { useSyncExternalStore } from "react";
import type { Role } from "./api/types";

// The Owner/Helper switch is a per-device convenience, so it lives in
// localStorage. It may be unavailable (private mode), hence the try/catch.

const storageKey = "role";
const defaultRole: Role = "owner";

function readStored(): Role {
  try {
    const v = localStorage.getItem(storageKey);
    return v === "owner" || v === "helper" ? v : defaultRole;
  } catch {
    return defaultRole;
  }
}

let current: Role = readStored();
const listeners = new Set<() => void>();

export function getRole(): Role {
  return current;
}

export function setRole(role: Role): void {
  current = role;
  try {
    localStorage.setItem(storageKey, role);
  } catch {
    // Not saved; the switch still works for this visit.
  }
  listeners.forEach((l) => l());
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useRole(): Role {
  return useSyncExternalStore(subscribe, getRole);
}

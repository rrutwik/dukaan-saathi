import type { MovementKind, SuggestionAction, Unit } from "./api/types";

// UI labels, in English. Replies come from the server in the language the
// command was spoken in (English or Hinglish); these are only the app's own labels.

export const appName = "Dukaan Saathi";

export const ui = {
  navHome: "Home",
  navInventory: "Inventory",
  navToday: "Today",
  owner: "Owner",
  helper: "Helper",
  roleLabel: "Who is using the app",

  inputLabel: "Type a command",
  inputPlaceholderOwner: "Speaking as Owner… e.g. Sold 5 Parle-G",
  inputPlaceholderHelper: "Speaking as Helper… e.g. Sold 5 Parle-G",
  send: "Send",
  tryTheseTitle: "Hold the mic and say, or tap one:",
  tryTypingTitle: "Type a command, or tap one:",
  micLabel: "Hold to speak a command",
  listening: "Listening…",
  releaseToSend: "release to send",
  voiceSending: "🎤 …",
  voiceNothing: "🎤 (nothing heard)",
  spoken: "spoken",
  playReply: "Play reply",
  micBlocked: "The microphone is blocked. Allow it in the browser's site settings, or type instead.",
  micMissing: "No microphone was found on this device. Please type instead.",
  micShort: "Hold the mic button down while you speak, then let go.",
  micInsecure: "Voice needs a secure (https) link. Please type instead.",
  micUnsupported: "This browser can't record voice. Please type instead.",
  voiceKeyMissing: "Voice key not set (SARVAM_API_KEY or GROQ_API_KEY). Please type instead.",
  examples: [
    "Paanch packet Parle-G bik gaye",
    "Do we have dedh kilo cheeni?",
    "Kya expire hone wala hai?",
    "Aaj kitna kamaya?",
  ],
  you: "You said",
  heard: "Understood",
  thinking: "Thinking…",
  yes: "Yes, correct",
  no: "No",
  saving: "Saving…",
  cancelled: "Cancelled",
  retry: "Try again",
  retryIn: (s: number) => `Try again (${s})`,
  networkError: "Couldn't reach the server. Check your internet and try again.",
  serverError: "Something went wrong on the server. Please try again in a moment.",
  keyMissingHint: "You can still view and edit stock in Inventory.",

  attentionTitle: "Needs attention",
  attentionLabel: (n: number) => (n === 0 ? "Nothing needs attention" : `${n} things need attention`),
  sectionExpiring: "Expiring",
  sectionOrder: "To order",
  sectionDead: "Not selling",
  close: "Close",
  insightsNone: "Nothing needs attention right now.",

  searchLabel: "Search products",
  searchPlaceholder: "Search… e.g. sugar, surf",
  noResults: "No products found.",
  stock: "Stock",
  sellable: "Sellable",
  mrp: "MRP (₹)",
  rate: "Rate (₹)",
  cost: "Cost (₹)",
  mrpShort: "MRP",
  rateShort: "Rate",
  costShort: "Cost",
  lowAt: "Low-stock level",
  expiry: "Expiry date",
  perDay: (n: string, unit: string) => `Sells about ${n} ${unit} a day`,
  notSelling: "No sales in the last 2 weeks",
  batches: "Batches",
  noBatches: "No stock.",
  noExpiry: "No expiry",
  expired: "EXPIRED",
  expiresIn: (days: number) => (days === 0 ? "Expires today" : days === 1 ? "Expires tomorrow" : `Expires in ${days} days`),
  expiredAgo: (days: number) => (days === 1 ? "Expired yesterday" : `Expired ${days} days ago`),
  low: "LOW",
  edit: "Edit",
  editDefaults: "Edit prices and level",
  editBatch: "Edit batch",
  save: "Save",
  cancel: "Cancel",
  ownerOnly: "Only the owner can edit products.",
  saveFailed: "Couldn't save. Please try again.",
  loading: "Loading…",
  loadFailed: "Couldn't load.",

  todayTitle: "Today",
  moneyIn: "Money in",
  profit: "Profit",
  loss: "Thrown away",
  salesCount: (n: number) => (n === 1 ? "1 sale" : `${n} sales`),
  receivedCount: (n: number) => (n === 1 ? "1 delivery" : `${n} deliveries`),
  discardedCount: (n: number) => (n === 1 ? "1 item removed" : `${n} items removed`),
  noMovements: "Nothing recorded today yet. Sales and deliveries you confirm show up here.",
  by: (role: string) => `by ${role}`,
};

export const unitLabel: Record<Unit, string> = {
  kg: "kg",
  g: "g",
  l: "L",
  ml: "ml",
  packet: "packet",
  piece: "piece",
};

export const actionLabel: Record<SuggestionAction, string> = {
  remove: "Expired",
  discount: "Discount",
  return: "Return",
  sell_first: "Sell first",
  order: "Order",
  dead: "Not selling",
};

export const movementLabel: Record<MovementKind, string> = {
  sale: "Sold",
  received: "Received",
  discard: "Removed",
  edit: "Recount",
  undo: "Undo",
};

/** Loose goods (kg, L) have a shop rate instead of a printed MRP. */
export function isLoose(u: Unit): boolean {
  return u === "kg" || u === "g" || u === "l" || u === "ml";
}

/** Formats paise as rupees with Indian digit groups, e.g. 124050 → "₹1,240.50". */
export function rupees(paise: number): string {
  const r = paise / 100;
  return `₹${r.toLocaleString("en-IN", { maximumFractionDigits: 2, minimumFractionDigits: Number.isInteger(r) ? 0 : 2 })}`;
}

/** Formats a quantity with at most 1 decimal, e.g. 8.2857 → "8.3". */
export function qty(n: number): string {
  return n.toLocaleString("en-IN", { maximumFractionDigits: 1 });
}

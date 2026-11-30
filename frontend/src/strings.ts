import type { MovementKind, ReplyLanguage, SuggestionAction, Unit } from "./api/types";

// UI labels, in English. Replies come from the server in the language the
// command was spoken in (English or Hinglish); these are only the app's own labels.

export const appName = "Dukaan Saathi";

export const ui = {
  navHome: "Home",
  navInventory: "Inventory",
  navToday: "Today",
  navSettings: "Settings",
  navLabel: "Main",
  owner: "Owner",
  helper: "Helper",
  roleLabel: "Who is using the app",
  ownerMode: "Owner mode",
  helperMode: "Helper mode",

  inputLabel: "Type a command",
  inputPlaceholder: "Type what happened…",
  send: "Send",
  emptyTitle: "Hold the mic and speak",
  emptyTitleTyping: "Type what happened in the shop",
  emptyHint: "Hindi, English or both. Nothing is saved until you tap Yes.",
  tryThese: "Or tap one to try",
  micLabel: "Hold to speak a command",
  holdToSpeak: "Hold to speak",
  typeInstead: "Type instead",
  speakInstead: "Speak instead",
  listening: "Listening",
  releaseToSend: "Let go to send",
  slideToCancel: "Slide away to cancel",
  releaseToCancel: "Let go to cancel",
  voiceCancelled: "Cancelled. Nothing was sent.",
  voiceSending: "Voice note",
  understanding: "Understanding…",
  todayMoney: "sold today",
  todayLow: "running low",
  todayExpiring: "expiring",
  askLow: "Kya khatam hone wala hai?",
  askExpiring: "Kya expire hone wala hai?",
  voiceNothing: "(nothing heard)",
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
  yes: "Yes, save it",
  no: "No",
  saving: "Saving…",
  cancelled: "Cancelled",
  retry: "Try again",
  retryIn: (s: number) => `Try again in ${s}s`,
  networkError: "Couldn't reach the server. Check your internet and try again.",
  serverError: "Something went wrong on the server. Please try again in a moment.",
  keyMissingHint: "You can still view and edit stock in Inventory.",
  unsureTitle: "Did you say this?",
  confirmTitle: "Check and confirm",
  checkTitle: "Check the number",
  checkNot: (n: string) => `not ${n}`,
  saved: "Saved",
  undo: "Undo",
  undoLeft: (min: number) => (min <= 1 ? "under a minute left" : `${min} min left`),
  undoing: "Undoing…",
  undone: "Undone",

  attentionTitle: "Needs attention",
  attentionLabel: (n: number) => (n === 0 ? "Nothing needs attention" : `${n} things need attention`),
  sectionExpiring: "Expiring",
  sectionOrder: "To order",
  sectionDead: "Not selling",
  notOnBell: "(not counted on the bell)",
  close: "Close",
  insightsNone: "Nothing needs attention right now.",

  searchLabel: "Search products",
  searchPlaceholder: "Search, e.g. sugar, surf",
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
  perDayShort: (n: string, unit?: string) => (unit ? `${n} ${unit} a day` : `${n} a day`),
  ratePer: (price: string, unit: string) => `${price} a ${unit}`,
  notSelling: "No sales in the last 2 weeks",
  notSellingShort: "no sales in 2 weeks",
  canSell: "you can sell",
  sells: "Sells",
  batches: "Batches, in selling order",
  filterLabel: "Show",
  filterAll: "All",
  filterLow: "Low",
  filterExpiring: "Expiring",
  filterDead: "Not selling",
  ownerOnlyShort: "Only the owner can edit products.",
  noBatches: "No stock.",
  noExpiry: "No expiry",
  expired: "Expired",
  expiredExtra: (n: string) => `+${n} expired`,
  expiresIn: (days: number) => (days === 0 ? "Expires today" : days === 1 ? "Expires tomorrow" : `Expires in ${days} days`),
  expiredAgo: (days: number) => (days === 1 ? "Expired yesterday" : `Expired ${days} days ago`),
  low: "Low",
  edit: "Edit",
  editDefaults: "Edit prices and low-stock level",
  editBatch: "Edit batch",
  save: "Save",
  cancel: "Cancel",
  ownerOnly: "Only the owner can edit products. Switch to Owner at the top.",
  saveFailed: "Couldn't save. Please try again.",
  loading: "Loading…",
  loadFailed: "Couldn't load.",

  countBannerTitle: "Weekly count",
  countBannerText: (n: number) => (n === 1 ? "1 fast seller to check" : `${n} fast sellers to check`),
  countStart: "Start",
  countTitle: "Weekly count",
  countIntro:
    "These sell fastest, so they drift most from missed sales. Count each on the shelf, expired ones included, and enter the number.",
  countExpected: "The app says",
  countLabel: (unit: string) => `Counted (${unit})`,
  countMatches: "Matches",
  countSave: "Save count",
  countDone: "Counted",
  countDiff: (d: string) => `Stock corrected by ${d}`,
  countAllDone: "All counted. See you next week.",
  countNone: "Nothing to count this week.",
  back: "Back",

  todayTitle: "Today",
  moneyIn: "Money in",
  profit: "Profit",
  lossOnSales: "Loss on sales",
  profitSub: "Sales minus cost",
  loss: "Thrown away",
  salesCount: (n: number) => (n === 1 ? "1 sale" : `${n} sales`),
  salesAndDeliveries: (sales: number, deliveries: number) =>
    `${sales === 1 ? "1 sale" : `${sales} sales`}, ${deliveries === 1 ? "1 delivery" : `${deliveries} deliveries`}`,
  belowCost: (names: string) =>
    `Sold below cost today: ${names}. If a delivery's total price was saved as the cost per unit, fix that batch's cost in Inventory.`,
  discardedCount: (n: number) => (n === 1 ? "1 item removed" : `${n} items removed`),
  noMovements: "Nothing recorded today yet. Sales and deliveries you confirm show up here.",
  by: (role: string) => `by ${role}`,
  perUnit: (price: string, unit: string) => `${price} per ${unit}`,
  undoneTag: "undone",

  settingsTitle: "Settings",
  replyLanguageTitle: "Reply language",
  replyLanguageHint: "The language the app answers and speaks in.",
  comingSoon: "Coming soon: Marathi, Gujarati, Bengali, Tamil, Telugu, Kannada.",
  nicknamesTitle: "Nicknames",
  nicknamesHint: "Your own names for products, so the app understands them. For example “laal sabun” for Lifebuoy.",
  nicknamesNone: "No nicknames yet.",
  nicknamesOwnerOnly: "Only the owner can add or remove nicknames.",
  nicknameProduct: "Product",
  nicknameChoose: "Choose a product",
  nicknameName: "Nickname",
  nicknamePlaceholder: "e.g. laal sabun",
  nicknameAdd: "Add nickname",
  nicknameRemove: (alias: string) => `Remove nickname ${alias}`,
  remove: "Remove",
  voiceTitle: "Voice",
  voiceOn: "Voice commands are on.",
  voiceOff: "Voice is off: no speech key is set. Typing still works.",
  voiceServer: "Replies are spoken with the Sarvam voice.",
  voiceBrowser: "Replies are spoken with this device's own voice.",
};

export const replyLanguageLabel: Record<ReplyLanguage, { title: string; hint: string }> = {
  same_as_spoken: { title: "Same as I speak", hint: "Hindi or Hinglish gets Hindi, English gets English." },
  hi: { title: "Hindi", hint: "Always answer in Hindi." },
  en: { title: "English", hint: "Always answer in English." },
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
  edit: "Counted",
  undo: "Undo",
};

/** A count with its unit, e.g. "1 packet", "48 packets", "2.5 kg". */
export function amountText(n: number, u: Unit): string {
  return `${qty(n)} ${unitText(n, u)}`;
}

/** The unit word for an amount: "packets" for 48, "packet" for 1, "kg" always. */
export function unitText(n: number, u: Unit): string {
  const counted = u === "packet" || u === "piece";
  return `${unitLabel[u]}${counted && n !== 1 ? "s" : ""}`;
}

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

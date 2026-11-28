import type { Unit } from "./api/types";

// UI labels, in simple Hinglish. Replies come from the server in the
// language chosen there; these are only the app's own labels.

export const appName = "Dukaan Saathi";

export const ui = {
  navHome: "Home",
  navInventory: "Saaman",
  owner: "Malik",
  helper: "Helper",
  roleLabel: "Kaun use kar raha hai",
  lowBadge: (n: number) => `${n} kam`,

  inputLabel: "Command likhiye",
  inputPlaceholder: "Jaise: Paanch packet Parle-G bik gaye",
  send: "Bhejo",
  tryTheseTitle: "Ye bol kar ya likh kar dekhiye:",
  examples: ["Paanch packet Parle-G bik gaye", "Do we have dedh kilo cheeni?", "Kya khatam hone wala hai?"],
  you: "Aapne kaha",
  heard: "Samjha",
  thinking: "Soch raha hoon…",
  yes: "Haan, sahi hai",
  no: "Nahi",
  retry: "Phir try karein",
  retryIn: (s: number) => `Phir try karein (${s})`,
  networkError: "Server se baat nahi ho payi. Internet check karke phir try karein.",
  serverError: "Server mein dikkat aayi. Thodi der baad phir try karein.",
  keyMissingHint: "Abhi sirf Saaman dekh aur badal sakte hain.",

  searchLabel: "Saaman dhoondhiye",
  searchPlaceholder: "Dhoondhiye… jaise cheeni, sarf",
  noResults: "Kuch nahi mila.",
  stock: "Stock",
  price: "Daam (₹)",
  lowAt: "Kam hone ka level",
  low: "KAM",
  edit: "Badlein",
  save: "Save karein",
  cancel: "Rehne do",
  ownerOnly: "Sirf Malik saaman badal sakte hain.",
  saveFailed: "Save nahi hua. Phir try karein.",
  loading: "Load ho raha hai…",
  loadFailed: "Load nahi ho paya.",
};

export const unitLabel: Record<Unit, string> = {
  kg: "kg",
  g: "g",
  l: "L",
  ml: "ml",
  packet: "packet",
  piece: "piece",
};

/** Formats paise as rupees, e.g. 4550 → "₹45.50". */
export function rupees(paise: number): string {
  const r = paise / 100;
  return `₹${Number.isInteger(r) ? r : r.toFixed(2)}`;
}

// Mirrors the Go JSON types in backend/internal/api and backend/internal/command.

export type Role = "owner" | "helper";
export type Unit = "kg" | "g" | "l" | "ml" | "packet" | "piece";
export type ReplyLanguage = "same_as_spoken" | "hi" | "en";
export type Lang = "hi" | "en";
export type ReplyKind = "answer" | "confirm" | "clarify" | "error" | "key_missing";
export type MovementKind = "sale" | "received" | "discard" | "edit" | "undo";
export type Severity = "high" | "medium" | "low";
export type SuggestionAction = "remove" | "discount" | "return" | "sell_first" | "order" | "dead";

export interface ReplyItem {
  name: string;
  amount?: string;
  before?: string;
  after?: string;
  detail?: string;
  lines?: string[]; // one per change to this product, in a confirm card
  low?: boolean;
}

export interface Reply {
  kind: ReplyKind;
  display: string;
  speech: string;
  lang: Lang;
  heard?: string;
  pending_id?: number;
  items?: ReplyItem[];
  notes?: string[];
  retry?: boolean;
  retry_after_sec?: number;
  unsure?: boolean; // "Did you say …?": not clearly understood, nothing saved yet
  checks?: NumberCheck[]; // numbers with a sound-alike, shown large
  undo_sec?: number; // the change just saved can be undone this long
}

/** A number that sounds like another one: pandrah 15 / pachaas 50. */
export interface NumberCheck {
  product: string;
  said: string;
  not: string;
}

export interface Nickname {
  id: number;
  product_id: number;
  product: string;
  alias: string;
}

export interface Session {
  reply_language: ReplyLanguage;
  low_stock_count: number;
  expiring_count: number;
  reorder_count: number;
  llm_ready: boolean;
  voice_ready: boolean; // a speech-to-text key is set
  tts_ready: boolean; // provider voice; otherwise the browser speaks
}

export interface VoiceReply {
  transcript: string;
  reply: Reply;
}

export interface Batch {
  id: number;
  qty: number; // display units
  mrp_paise: number;
  cost_paise: number;
  expires_on: string; // YYYY-MM-DD, "" for none
  days_to_expiry?: number; // negative when expired
  expired: boolean;
}

export interface Product {
  id: number;
  name: string;
  name_hi: string;
  unit: Unit;
  stock: number; // display units, all batches
  sellable: number; // display units, not expired
  mrp_paise: number;
  cost_paise: number;
  low_stock_at: number; // display units
  low: boolean;
  per_day: number; // usual sales, display units per day
  aliases: string[];
  batches: Batch[]; // sell order first, expired last
}

export interface ProductUpdate {
  mrp_paise?: number;
  cost_paise?: number;
  low_stock_at?: number;
}

export interface BatchUpdate {
  qty?: number;
  mrp_paise?: number;
  cost_paise?: number;
  expires_on?: string;
}

export interface Suggestion {
  product_id: number;
  product: string;
  action: SuggestionAction;
  reason: string;
  severity: Severity;
}

export interface Insights {
  expiring: Suggestion[];
  reorder: Suggestion[];
  dead: Suggestion[];
}

export interface Movement {
  id: number;
  at: string; // RFC 3339
  kind: MovementKind;
  product: string;
  unit: Unit;
  qty: number; // display units, signed
  price_paise?: number; // sale price; a delivery's cost is sent to the owner only
  role: Role;
  undone?: boolean; // reversed by Undo; left out of the totals
  undo_id?: number; // set while this role can still undo it
}

export interface Today {
  date: string;
  sales: number;
  revenue_paise: number;
  profit_paise?: number; // owner only
  received: number;
  discarded: number;
  loss_paise?: number; // owner only
  below_cost?: string[]; // owner only: products sold under their saved cost today
  movements: Movement[];
}

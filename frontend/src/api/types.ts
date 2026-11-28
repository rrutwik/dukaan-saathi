// Mirrors the Go JSON types in backend/internal/api and backend/internal/command.

export type Role = "owner" | "helper";
export type Unit = "kg" | "g" | "l" | "ml" | "packet" | "piece";
export type ReplyLanguage = "same_as_spoken" | "hi" | "en";
export type Lang = "hi" | "en";
export type ReplyKind = "answer" | "confirm" | "clarify" | "error" | "key_missing";

export interface ReplyItem {
  name: string;
  amount?: string;
  before?: string;
  after?: string;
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
  retry?: boolean;
  retry_after_sec?: number;
}

export interface Session {
  reply_language: ReplyLanguage;
  low_stock_count: number;
  llm_ready: boolean;
}

export interface Product {
  id: number;
  name: string;
  name_hi: string;
  unit: Unit;
  stock: number; // display units
  price_paise: number;
  low_stock_at: number; // display units
  low: boolean;
  aliases: string[];
}

export interface ProductUpdate {
  stock?: number;
  price_paise?: number;
  low_stock_at?: number;
}

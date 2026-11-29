import { getRole } from "../role";
import type {
  BatchUpdate,
  Insights,
  Lang,
  Nickname,
  Product,
  ProductUpdate,
  Reply,
  ReplyLanguage,
  Session,
  Today,
  VoiceReply,
} from "./types";

/** An HTTP error from the API, or status 0 when the server couldn't be reached. */
export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function send(path: string, init: RequestInit = {}): Promise<Response> {
  // A FormData body sets its own multipart Content-Type with the boundary.
  const json = !(init.body instanceof FormData);
  let res: Response;
  try {
    res = await fetch(`/api${path}`, {
      ...init,
      credentials: "same-origin",
      headers: {
        ...(json ? { "Content-Type": "application/json" } : {}),
        "X-Role": getRole(),
        ...init.headers,
      },
    });
  } catch {
    throw new ApiError(0, "network");
  }
  if (!res.ok) {
    let message = res.statusText;
    try {
      const body = (await res.json()) as { error?: string };
      if (body.error) message = body.error;
    } catch {
      // Not JSON, e.g. an nginx error page while the API restarts.
    }
    throw new ApiError(res.status, message);
  }
  return res;
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  return (await (await send(path, init)).json()) as T;
}

// httpNoContent: /speak answers 204 when the browser's own voice should be used.
const httpNoContent = 204;

/** The previous command and its reply. */
export interface Earlier {
  said: string;
  reply: string;
}

export const api = {
  session: () => request<Session>("/session"),
  products: (q: string) => request<Product[]>(`/products?q=${encodeURIComponent(q)}`),
  updateProduct: (id: number, update: ProductUpdate) =>
    request<Product>(`/products/${id}`, { method: "PATCH", body: JSON.stringify(update) }),
  updateBatch: (id: number, update: BatchUpdate) =>
    request<Product>(`/batches/${id}`, { method: "PATCH", body: JSON.stringify(update) }),
  insights: () => request<Insights>("/insights"),
  today: () => request<Today>("/today"),
  /** earlier is the previous exchange, so a follow-up ("5", "nahi, 15") is understood. */
  command: (text: string, earlier?: Earlier) =>
    request<Reply>("/command", { method: "POST", body: JSON.stringify({ text, earlier }) }),
  voice: (clip: Blob, earlier?: Earlier) => {
    const form = new FormData();
    form.append("audio", clip, "clip");
    if (earlier) {
      form.append("earlier_said", earlier.said);
      form.append("earlier_reply", earlier.reply);
    }
    return request<VoiceReply>("/voice", { method: "POST", body: form });
  },
  /** The reply as audio, or null when the browser should speak it itself. */
  speak: async (text: string, lang: Lang): Promise<Blob | null> => {
    const res = await send("/speak", { method: "POST", body: JSON.stringify({ text, lang }) });
    return res.status === httpNoContent ? null : res.blob();
  },
  confirm: (pendingId: number) => request<Reply>(`/pending/${pendingId}/confirm`, { method: "POST" }),
  cancel: (pendingId: number) => request<Reply>(`/pending/${pendingId}/cancel`, { method: "POST" }),
  undo: (pendingId: number) => request<Reply>(`/pending/${pendingId}/undo`, { method: "POST" }),
  setReplyLanguage: (reply_language: ReplyLanguage) =>
    request<Session>("/settings", { method: "PATCH", body: JSON.stringify({ reply_language }) }),
  nicknames: () => request<Nickname[]>("/nicknames"),
  addNickname: (product_id: number, alias: string) =>
    request<Nickname[]>("/nicknames", { method: "POST", body: JSON.stringify({ product_id, alias }) }),
  deleteNickname: (id: number) => request<Nickname[]>(`/nicknames/${id}`, { method: "DELETE" }),
  recount: () => request<Product[]>("/recount"),
  count: (id: number, qty: number) =>
    request<Product>(`/products/${id}/count`, { method: "POST", body: JSON.stringify({ qty }) }),
};

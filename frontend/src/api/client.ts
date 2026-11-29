import { getRole } from "../role";
import type {
  BatchUpdate,
  Insights,
  Lang,
  Product,
  ProductUpdate,
  Reply,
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

export const api = {
  session: () => request<Session>("/session"),
  products: (q: string) => request<Product[]>(`/products?q=${encodeURIComponent(q)}`),
  updateProduct: (id: number, update: ProductUpdate) =>
    request<Product>(`/products/${id}`, { method: "PATCH", body: JSON.stringify(update) }),
  updateBatch: (id: number, update: BatchUpdate) =>
    request<Product>(`/batches/${id}`, { method: "PATCH", body: JSON.stringify(update) }),
  insights: () => request<Insights>("/insights"),
  today: () => request<Today>("/today"),
  command: (text: string) =>
    request<Reply>("/command", { method: "POST", body: JSON.stringify({ text }) }),
  voice: (clip: Blob) => {
    const form = new FormData();
    form.append("audio", clip, "clip");
    return request<VoiceReply>("/voice", { method: "POST", body: form });
  },
  /** The reply as audio, or null when the browser should speak it itself. */
  speak: async (text: string, lang: Lang): Promise<Blob | null> => {
    const res = await send("/speak", { method: "POST", body: JSON.stringify({ text, lang }) });
    return res.status === httpNoContent ? null : res.blob();
  },
  confirm: (pendingId: number) => request<Reply>(`/pending/${pendingId}/confirm`, { method: "POST" }),
  cancel: (pendingId: number) => request<Reply>(`/pending/${pendingId}/cancel`, { method: "POST" }),
};

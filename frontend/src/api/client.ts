import { getRole } from "../role";
import type { Product, ProductUpdate, Reply, Session } from "./types";

/** An HTTP error from the API, or status 0 when the server couldn't be reached. */
export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/api${path}`, {
      ...init,
      credentials: "same-origin",
      headers: {
        "Content-Type": "application/json",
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
  return (await res.json()) as T;
}

export const api = {
  session: () => request<Session>("/session"),
  products: (q: string) => request<Product[]>(`/products?q=${encodeURIComponent(q)}`),
  updateProduct: (id: number, update: ProductUpdate) =>
    request<Product>(`/products/${id}`, { method: "PATCH", body: JSON.stringify(update) }),
  command: (text: string) =>
    request<Reply>("/command", { method: "POST", body: JSON.stringify({ text }) }),
  confirm: (pendingId: number) => request<Reply>(`/pending/${pendingId}/confirm`, { method: "POST" }),
  cancel: (pendingId: number) => request<Reply>(`/pending/${pendingId}/cancel`, { method: "POST" }),
};

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRole } from "../role";
import { api } from "./client";
import type { BatchUpdate, ProductUpdate, ReplyLanguage, Role } from "./types";

export const keys = {
  session: ["session"] as const,
  products: (q: string) => ["products", q] as const,
  allProducts: ["products"] as const,
  // Insights and Today differ by role (a helper sees no profit or business suggestions).
  insights: (role: Role) => ["insights", role] as const,
  allInsights: ["insights"] as const,
  today: (role: Role) => ["today", role] as const,
  allToday: ["today"] as const,
  nicknames: ["nicknames"] as const,
  recount: ["recount"] as const,
};

export function useSession() {
  return useQuery({ queryKey: keys.session, queryFn: api.session });
}

export function useProducts(q: string) {
  return useQuery({
    queryKey: keys.products(q),
    queryFn: () => api.products(q),
    placeholderData: keepPreviousData,
  });
}

export function useInsights() {
  const role = useRole();
  return useQuery({ queryKey: keys.insights(role), queryFn: api.insights });
}

export function useToday() {
  const role = useRole();
  return useQuery({ queryKey: keys.today(role), queryFn: api.today });
}

export function useNicknames() {
  return useQuery({ queryKey: keys.nicknames, queryFn: api.nicknames });
}

export function useRecount() {
  return useQuery({ queryKey: keys.recount, queryFn: api.recount });
}

/** Refreshes everything that shows stock after a change. */
export function useStockChanged() {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: keys.allProducts });
    qc.invalidateQueries({ queryKey: keys.session });
    qc.invalidateQueries({ queryKey: keys.allInsights });
    qc.invalidateQueries({ queryKey: keys.allToday });
    qc.invalidateQueries({ queryKey: keys.recount });
  };
}

export function useUpdateProduct() {
  const stockChanged = useStockChanged();
  return useMutation({
    mutationFn: ({ id, update }: { id: number; update: ProductUpdate }) => api.updateProduct(id, update),
    onSuccess: stockChanged,
  });
}

export function useUpdateBatch() {
  const stockChanged = useStockChanged();
  return useMutation({
    mutationFn: ({ id, update }: { id: number; update: BatchUpdate }) => api.updateBatch(id, update),
    onSuccess: stockChanged,
  });
}

export function useCount() {
  const stockChanged = useStockChanged();
  return useMutation({
    mutationFn: ({ id, qty }: { id: number; qty: number }) => api.count(id, qty),
    onSuccess: stockChanged,
  });
}

export function useUndo() {
  const stockChanged = useStockChanged();
  return useMutation({ mutationFn: (pendingId: number) => api.undo(pendingId), onSuccess: stockChanged });
}

export function useSetReplyLanguage() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (rl: ReplyLanguage) => api.setReplyLanguage(rl),
    onSuccess: (session) => qc.setQueryData(keys.session, session),
  });
}

export function useAddNickname() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ productId, alias }: { productId: number; alias: string }) => api.addNickname(productId, alias),
    onSuccess: (list) => {
      qc.setQueryData(keys.nicknames, list);
      qc.invalidateQueries({ queryKey: keys.allProducts });
    },
  });
}

export function useDeleteNickname() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => api.deleteNickname(id),
    onSuccess: (list) => {
      qc.setQueryData(keys.nicknames, list);
      qc.invalidateQueries({ queryKey: keys.allProducts });
    },
  });
}

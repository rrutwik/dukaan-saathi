import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "./client";
import type { ProductUpdate } from "./types";

export const keys = {
  session: ["session"] as const,
  products: (q: string) => ["products", q] as const,
  allProducts: ["products"] as const,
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

/** Refreshes everything that shows stock after a change. */
export function useStockChanged() {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: keys.allProducts });
    qc.invalidateQueries({ queryKey: keys.session });
  };
}

export function useUpdateProduct() {
  const stockChanged = useStockChanged();
  return useMutation({
    mutationFn: ({ id, update }: { id: number; update: ProductUpdate }) => api.updateProduct(id, update),
    onSuccess: stockChanged,
  });
}

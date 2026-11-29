-- Undo: each movement remembers the confirmed change it came from, and a
-- confirmed change remembers the product defaults (MRP, cost) it replaced.
ALTER TABLE movements ADD COLUMN pending_id INTEGER;
CREATE INDEX movements_pending ON movements (pending_id);
CREATE INDEX movements_undo_of ON movements (undo_of);

ALTER TABLE pending ADD COLUMN undone_at INTEGER;
ALTER TABLE pending ADD COLUMN defaults TEXT NOT NULL DEFAULT '{}'; -- JSON {product_id: {mrp_before, cost_before, mrp_after, cost_after}}

-- Weekly recount: the day the owner last counted the product, '' for never.
ALTER TABLE products ADD COLUMN counted_on TEXT NOT NULL DEFAULT '';

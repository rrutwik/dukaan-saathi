-- Batches: stock is now held per batch (MRP, cost, expiry). Demo shops are
-- disposable, so every table is recreated; old cookies get a fresh shop.

DROP TABLE pending;
DROP TABLE movements;
DROP TABLE aliases;
DROP TABLE products;
DROP TABLE suppliers;
DROP TABLE shops;

CREATE TABLE shops (
    id             TEXT PRIMARY KEY,
    created_at     INTEGER NOT NULL,
    last_seen_at   INTEGER NOT NULL,
    reply_language TEXT    NOT NULL DEFAULT 'same_as_spoken'
);

CREATE INDEX shops_last_seen ON shops (last_seen_at);

CREATE TABLE suppliers (
    id          INTEGER PRIMARY KEY,
    shop_id     TEXT    NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    phone       TEXT    NOT NULL DEFAULT '',
    lead_days   INTEGER NOT NULL, -- days from order to delivery
    return_days INTEGER NOT NULL  -- accepts returns only while at least this many days remain before expiry
);

CREATE TABLE products (
    id           INTEGER PRIMARY KEY,
    shop_id      TEXT    NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    name_hi      TEXT    NOT NULL DEFAULT '',
    unit         TEXT    NOT NULL,
    mrp_paise    INTEGER NOT NULL CHECK (mrp_paise >= 0),  -- current MRP per display unit
    cost_paise   INTEGER NOT NULL CHECK (cost_paise >= 0), -- usual cost per display unit
    low_stock_at INTEGER NOT NULL CHECK (low_stock_at >= 0),
    supplier_id  INTEGER REFERENCES suppliers (id) ON DELETE SET NULL
);

CREATE INDEX products_shop ON products (shop_id);

CREATE TABLE aliases (
    id         INTEGER PRIMARY KEY,
    shop_id    TEXT    NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    product_id INTEGER NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    alias      TEXT    NOT NULL,
    source     TEXT    NOT NULL,
    UNIQUE (product_id, alias)
);

CREATE INDEX aliases_shop ON aliases (shop_id);

-- Stock of one product at one MRP, cost and expiry. Deliveries with the
-- same three merge into one batch.
CREATE TABLE batches (
    id          INTEGER PRIMARY KEY,
    shop_id     TEXT    NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    product_id  INTEGER NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    qty         INTEGER NOT NULL CHECK (qty >= 0), -- base units
    mrp_paise   INTEGER NOT NULL,
    cost_paise  INTEGER NOT NULL,
    expires_on  TEXT    NOT NULL DEFAULT '', -- YYYY-MM-DD, '' for none
    received_at INTEGER NOT NULL
);

CREATE INDEX batches_product ON batches (product_id);

CREATE TABLE movements (
    id          INTEGER PRIMARY KEY,
    shop_id     TEXT    NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    product_id  INTEGER NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    batch_id    INTEGER REFERENCES batches (id) ON DELETE SET NULL,
    kind        TEXT    NOT NULL, -- sale | received | discard | edit | undo
    delta       INTEGER NOT NULL, -- base units
    price_paise INTEGER NOT NULL DEFAULT 0, -- sale: price per display unit; received: cost
    cost_paise  INTEGER NOT NULL DEFAULT 0, -- batch cost per display unit, for profit
    role        TEXT    NOT NULL,
    transcript  TEXT    NOT NULL DEFAULT '',
    happened_on TEXT    NOT NULL, -- YYYY-MM-DD in the shop's zone
    created_at  INTEGER NOT NULL,
    undo_of     INTEGER REFERENCES movements (id)
);

CREATE INDEX movements_shop_day ON movements (shop_id, happened_on);

CREATE TABLE pending (
    id         INTEGER PRIMARY KEY,
    shop_id    TEXT    NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    role       TEXT    NOT NULL,
    transcript TEXT    NOT NULL,
    lang       TEXT    NOT NULL,
    steps      TEXT    NOT NULL, -- JSON array of ledger steps, replayed on confirm
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
);

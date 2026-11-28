-- Every table carries shop_id; every query filters by it.
-- Times are unix seconds. Stock and quantities are whole base units
-- (grams for kg/g, millilitres for l/ml, pieces otherwise).

CREATE TABLE shops (
    id             TEXT PRIMARY KEY,
    created_at     INTEGER NOT NULL,
    last_seen_at   INTEGER NOT NULL,
    reply_language TEXT    NOT NULL DEFAULT 'same_as_spoken'
);

CREATE INDEX shops_last_seen ON shops (last_seen_at);

CREATE TABLE suppliers (
    id      INTEGER PRIMARY KEY,
    shop_id TEXT NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    name    TEXT NOT NULL,
    phone   TEXT NOT NULL DEFAULT ''
);

CREATE TABLE products (
    id           INTEGER PRIMARY KEY,
    shop_id      TEXT    NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    name_hi      TEXT    NOT NULL DEFAULT '', -- Devanagari, used for spoken replies
    unit         TEXT    NOT NULL,
    stock        INTEGER NOT NULL CHECK (stock >= 0),
    price_paise  INTEGER NOT NULL CHECK (price_paise >= 0), -- per one display unit
    low_stock_at INTEGER NOT NULL CHECK (low_stock_at >= 0),
    supplier_id  INTEGER REFERENCES suppliers (id) ON DELETE SET NULL
);

CREATE INDEX products_shop ON products (shop_id);

CREATE TABLE aliases (
    id         INTEGER PRIMARY KEY,
    shop_id    TEXT NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    product_id INTEGER NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    alias      TEXT NOT NULL,
    source     TEXT NOT NULL, -- seed | owner
    UNIQUE (product_id, alias)
);

CREATE INDEX aliases_shop ON aliases (shop_id);

CREATE TABLE movements (
    id          INTEGER PRIMARY KEY,
    shop_id     TEXT    NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    product_id  INTEGER NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    kind        TEXT    NOT NULL, -- sale | received | edit | undo
    delta       INTEGER NOT NULL,
    stock_after INTEGER NOT NULL,
    role        TEXT    NOT NULL,
    transcript  TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    undo_of     INTEGER REFERENCES movements (id)
);

CREATE INDEX movements_shop_time ON movements (shop_id, created_at);

-- A proposed stock change waiting for Yes. The client confirms it by id,
-- so it can never send its own stock numbers.
CREATE TABLE pending (
    id         INTEGER PRIMARY KEY,
    shop_id    TEXT    NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    kind       TEXT    NOT NULL,
    role       TEXT    NOT NULL,
    transcript TEXT    NOT NULL,
    lang       TEXT    NOT NULL,
    changes    TEXT    NOT NULL, -- JSON array of {product_id, delta}
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
);

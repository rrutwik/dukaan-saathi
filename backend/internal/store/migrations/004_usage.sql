-- Provider calls per shop per day, for the daily caps. No foreign key to
-- shops: deleting an idle shop must not lower the shop-wide count.
CREATE TABLE usage (
    day     TEXT    NOT NULL, -- YYYY-MM-DD in the shop's zone
    shop_id TEXT    NOT NULL,
    kind    TEXT    NOT NULL, -- llm | stt | tts
    count   INTEGER NOT NULL,
    PRIMARY KEY (day, shop_id, kind)
);

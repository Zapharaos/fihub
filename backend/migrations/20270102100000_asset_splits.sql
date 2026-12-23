-- +goose Up
-- +goose StatementBegin

-- 1. Share splits of the assets, published by the price providers. The closes of a provider are adjusted for every
-- split (as if it had always existed): asset_prices keeps them that way, and the portfolio engine, which multiplies
-- them by the quantities really held, converts them back with these ratios.
CREATE TABLE "asset_splits"
(
    "asset_id"   uuid            NOT NULL REFERENCES "assets" ("id") ON DELETE CASCADE,
    -- First day quoted after the split
    "split_date" date            NOT NULL,
    -- New shares per old share (10 for a 10:1 split, 0.125 for a 1:8 reverse split)
    "ratio"      numeric(28, 10) NOT NULL,
    PRIMARY KEY ("asset_id", "split_date"),
    CONSTRAINT "asset_splits_ratio_check" CHECK ("ratio" > 0)
);

-- 2. Whether the splits over the whole cached history of the asset are known
ALTER TABLE "assets" ADD COLUMN "splits_synced" boolean NOT NULL DEFAULT FALSE;

-- 3. A new split changes the value of the positions held before it
CREATE FUNCTION "portfolio_mark_dirty_splits"() RETURNS trigger AS
$$
BEGIN
    INSERT INTO "portfolio_dirty" ("account_id", "user_id", "from_date")
    SELECT t."account_id", t."user_id", MIN((t."date" AT TIME ZONE 'UTC')::date)
    FROM "transactions" t
    WHERE t."asset_id" = NEW."asset_id"
    GROUP BY t."account_id", t."user_id"
    ON CONFLICT ("account_id") DO UPDATE
        SET "from_date"  = LEAST("portfolio_dirty"."from_date", EXCLUDED."from_date"),
            "version"    = "portfolio_dirty"."version" + 1,
            "updated_at" = NOW();
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER "asset_splits_portfolio_dirty"
    AFTER INSERT OR UPDATE ON "asset_splits"
    FOR EACH ROW EXECUTE FUNCTION "portfolio_mark_dirty_splits"();

-- 4. Fetch the splits of the held assets promptly, without waiting for the daily refresh
INSERT INTO "pricing_pending" ("asset_id")
SELECT DISTINCT a."id"
FROM "assets" a JOIN "transactions" t ON t."asset_id" = a."id"
WHERE a."price_source" = 'yahoo' AND a."price_source_id" IS NOT NULL
ON CONFLICT ("asset_id") DO NOTHING;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS "asset_splits";
DROP FUNCTION IF EXISTS "portfolio_mark_dirty_splits"();
ALTER TABLE "assets" DROP COLUMN IF EXISTS "splits_synced";

-- +goose StatementEnd

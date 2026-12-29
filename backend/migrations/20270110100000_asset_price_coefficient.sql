-- +goose Up
-- +goose StatementBegin

-- 1. Units of the quoted security held by one unit of the asset: an unlisted fund invested in a listed share (e.g. an
-- employee share fund) follows the quote of that share. The closes in asset_prices already include the coefficient.
ALTER TABLE "assets"
    ADD COLUMN "price_coefficient" numeric(18, 10) NOT NULL DEFAULT 1,
    ADD CONSTRAINT "assets_price_coefficient_check" CHECK ("price_coefficient" > 0);

-- 2. A new coefficient rescales the cached closes (their triggers mark the portfolios dirty): the history stays
-- available without the provider.
-- shortcut: closes being fetched during the change keep the old coefficient, lock the asset if it is edited often
CREATE FUNCTION "assets_rescale_prices"() RETURNS trigger AS
$$
BEGIN
    UPDATE "asset_prices"
    SET "close" = ROUND("close" * NEW."price_coefficient" / OLD."price_coefficient", 10)
    WHERE "asset_id" = NEW."id" AND "source" IN ('yahoo', 'coingecko');
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER "assets_price_coefficient_update"
    AFTER UPDATE OF "price_coefficient" ON "assets"
    FOR EACH ROW
    WHEN (OLD."price_coefficient" IS DISTINCT FROM NEW."price_coefficient")
EXECUTE FUNCTION "assets_rescale_prices"();

-- 3. Splits of the units held by the users: a split of the quoted share does not change the units of a fund following
-- it (its coefficient has to be updated instead)
CREATE VIEW "asset_unit_splits" AS
SELECT s."asset_id", s."split_date", s."ratio"
FROM "asset_splits" s JOIN "assets" a ON a."id" = s."asset_id"
WHERE a."price_coefficient" = 1;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP VIEW IF EXISTS "asset_unit_splits";
-- back to the closes of the provider
UPDATE "assets" SET "price_coefficient" = 1 WHERE "price_coefficient" <> 1;
DROP TRIGGER IF EXISTS "assets_price_coefficient_update" ON "assets";
DROP FUNCTION IF EXISTS "assets_rescale_prices"();
ALTER TABLE "assets" DROP COLUMN IF EXISTS "price_coefficient";

-- +goose StatementEnd

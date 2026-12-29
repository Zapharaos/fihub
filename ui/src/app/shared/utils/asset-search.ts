import {decimalScale, isDecimalPositive, normalizeDecimal} from "@shared/utils/decimal";
import {ModelsAsset, ModelsAssetCandidate, ModelsAssetInput, ModelsAssetSearchResult} from "@core/api";

/** An option of the asset picker: a local asset, or a provider candidate to create on selection. */
export interface AssetOption {
  /** Unique key: the asset ID, or `source:source_id` for a candidate. */
  id: string;
  symbol: string;
  name?: string;
  isin?: string;
  exchange?: string;
  currency?: string;
  source?: string;
  logo_url?: string;
  asset?: ModelsAsset;
  candidate?: ModelsAssetCandidate;
}

export interface AssetOptionGroup {
  /** Translation key of the group. */
  label: string;
  items: AssetOption[];
}

/** Minimum query length before the price providers are searched. */
export const ASSET_SEARCH_MIN_LENGTH = 2;

export function assetToOption(asset: ModelsAsset): AssetOption {
  return {
    id: asset.id ?? '',
    symbol: asset.symbol ?? '',
    name: asset.name,
    isin: asset.isin,
    exchange: asset.exchange,
    currency: asset.quote_currency,
    source: asset.price_source,
    logo_url: asset.logo_url || undefined,
    asset,
  };
}

export function candidateToOption(candidate: ModelsAssetCandidate): AssetOption {
  return {
    id: `${candidate.source ?? ''}:${candidate.source_id ?? candidate.symbol ?? ''}`,
    symbol: candidate.symbol ?? '',
    name: candidate.name,
    isin: candidate.isin,
    exchange: candidate.exchange,
    currency: candidate.quote_currency,
    source: candidate.source,
    logo_url: candidate.logo_url || undefined,
    candidate,
  };
}

/** Builds the option groups of a search result: local assets first, then the provider candidates (empty groups dropped). */
export function buildAssetOptionGroups(result: ModelsAssetSearchResult | null | undefined): AssetOptionGroup[] {
  const groups: AssetOptionGroup[] = [
    {label: 'assets.select.group-local', items: (result?.assets ?? []).map(assetToOption)},
    {label: 'assets.select.group-providers', items: (result?.candidates ?? []).map(candidateToOption)},
  ];
  return groups.filter(g => g.items.length > 0);
}

/** Whether the closes of an asset are the ones of its provider multiplied by a coefficient. */
export function hasPriceCoefficient(asset: ModelsAsset | null | undefined): boolean {
  return !!asset?.price_coefficient && Number(asset.price_coefficient) !== 1;
}

/** API value of a price coefficient typed by the user, null when invalid (more than 0, at most 1000000, 10 decimals). */
export function normalizePriceCoefficient(value: unknown): string | null {
  const normalized = normalizeDecimal(value);
  return normalized !== null && isDecimalPositive(normalized) && Number(normalized) <= 1_000_000 && decimalScale(normalized) <= 10
    ? normalized : null;
}

/** Options whose quote another asset can follow: priced by a provider, without coefficient. */
export function buildQuoteOptionGroups(result: ModelsAssetSearchResult | null | undefined): AssetOptionGroup[] {
  return buildAssetOptionGroups({
    ...result,
    assets: (result?.assets ?? []).filter(a => !!a.price_source_id && !!a.quote_currency && !hasPriceCoefficient(a)),
    candidates: (result?.candidates ?? []).filter(c => !!c.quote_currency),
  });
}

/** Price mapping of an asset following the quote of an option. */
export function quoteToPriceMapping(option: AssetOption): Partial<ModelsAssetInput> {
  return {
    price_source: option.asset?.price_source ?? option.candidate?.source,
    price_source_id: option.asset?.price_source_id ?? option.candidate?.source_id,
    quote_currency: option.currency,
  };
}

/** Asset to create from a provider candidate, with its price mapping. */
export function candidateToAssetInput(candidate: ModelsAssetCandidate): ModelsAssetInput {
  return {
    symbol: (candidate.symbol ?? '').trim().toUpperCase(),
    name: (candidate.name ?? candidate.symbol ?? '').trim(),
    type: candidate.type,
    isin: candidate.isin ? candidate.isin.trim().toUpperCase() : undefined,
    exchange: candidate.exchange || undefined,
    quote_currency: candidate.quote_currency || undefined,
    price_source: candidate.source,
    price_source_id: candidate.source_id,
  };
}

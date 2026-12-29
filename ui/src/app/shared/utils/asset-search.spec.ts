import {
  buildAssetOptionGroups, buildQuoteOptionGroups, candidateToAssetInput, normalizePriceCoefficient, quoteToPriceMapping
} from "./asset-search";

describe('asset search utils', () => {
  it('should group local assets before provider candidates', () => {
    const groups = buildAssetOptionGroups({
      assets: [{id: 'a1', symbol: 'CW8', name: 'Amundi MSCI World', quote_currency: 'EUR', price_source: 'yahoo'}],
      candidates: [{symbol: 'AAPL', name: 'Apple Inc.', exchange: 'NMS', quote_currency: 'USD', source: 'yahoo', source_id: 'AAPL', type: 'stock'}],
    });

    expect(groups.map(g => g.label)).toEqual(['assets.select.group-local', 'assets.select.group-providers']);
    expect(groups[0].items[0]).toMatchObject({id: 'a1', symbol: 'CW8', currency: 'EUR', source: 'yahoo'});
    expect(groups[1].items[0]).toMatchObject({id: 'yahoo:AAPL', symbol: 'AAPL', exchange: 'NMS', currency: 'USD'});
    expect(groups[1].items[0].candidate).toBeDefined();
  });

  it('should drop empty groups', () => {
    expect(buildAssetOptionGroups({assets: [], candidates: []})).toEqual([]);
    expect(buildAssetOptionGroups(undefined)).toEqual([]);
  });

  it('should build the asset input with its price mapping', () => {
    expect(candidateToAssetInput({
      symbol: 'btc', name: 'Bitcoin', type: 'crypto', source: 'coingecko', source_id: 'bitcoin', quote_currency: 'EUR', exchange: '',
    })).toEqual({
      symbol: 'BTC', name: 'Bitcoin', type: 'crypto', isin: undefined, exchange: undefined,
      quote_currency: 'EUR', price_source: 'coingecko', price_source_id: 'bitcoin',
    });
  });
});

describe('price coefficient', () => {
  const share = {id: '1', symbol: 'GIB', price_source: 'yahoo', price_source_id: 'GIB', quote_currency: 'USD', price_coefficient: '1'} as const;

  it('normalizes the coefficients the API accepts', () => {
    expect(normalizePriceCoefficient('0,494')).toBe('0.494');
    for (const value of ['', '0', '-1', 'x', '1000001', '0.12345678901']) {
      expect(normalizePriceCoefficient(value)).toBeNull();
    }
  });

  it('only follows quoted assets without coefficient', () => {
    const groups = buildQuoteOptionGroups({
      assets: [share, {...share, id: '2', price_coefficient: '0.494'}, {id: '3', symbol: 'FE', price_source: 'manual', quote_currency: 'EUR'}],
      candidates: [{symbol: 'GIB-A', source: 'yahoo', source_id: 'GIB-A.TO', quote_currency: 'CAD'}, {symbol: 'X', source: 'yahoo', source_id: 'X'}],
    });
    expect(groups.map(g => g.items.map(i => i.symbol))).toEqual([['GIB'], ['GIB-A']]);
    expect(groups.map(g => quoteToPriceMapping(g.items[0]))).toEqual([
      {price_source: 'yahoo', price_source_id: 'GIB', quote_currency: 'USD'},
      {price_source: 'yahoo', price_source_id: 'GIB-A.TO', quote_currency: 'CAD'},
    ]);
  });
});

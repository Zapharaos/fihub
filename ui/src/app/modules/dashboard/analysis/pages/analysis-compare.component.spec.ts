import {TestBed} from '@angular/core/testing';
import {ActivatedRoute, convertToParamMap, Router} from '@angular/router';
import {TranslateService} from '@ngx-translate/core';
import {BehaviorSubject, of, Subject, throwError} from 'rxjs';
import {AssetsService, PortfolioService} from '@core/api';
import {AssetAliasService} from '@shared/services/asset-alias.service';
import {AnalysisApiService} from '../analysis-api.service';
import {AnalysisCompareComponent} from './analysis-compare.component';

interface Exposed {
  ngOnInit: () => void;
  options: () => Record<'a' | 'b', {items: {ref: string}[]}[]>;
  errorKey: () => string | null;
  loading: () => boolean;
  downloading: () => string;
  swap: () => void;
  value: (v: number | null, format: string, difference?: boolean) => string;
}

describe('AnalysisCompareComponent', () => {
  function setup(params: Record<string, string>, compare = jest.fn().mockReturnValue(of({points: []}))) {
    const params$ = new BehaviorSubject(convertToParamMap(params));
    const assets = {getAsset: jest.fn((id: string) => of({id, symbol: 'SPY', name: 'S&P 500'})), getAssetPrices: jest.fn().mockReturnValue(of([]))};
    const router = {navigate: jest.fn()};
    TestBed.configureTestingModule({
      providers: [
        {provide: AnalysisApiService, useValue: {compare}},
        {provide: PortfolioService, useValue: {
          getPortfolioPositions: () => of({positions: [{asset_id: '1', symbol: 'CW8'}, {asset_id: '2', symbol: 'BTC'}]}),
          getPortfolioAccountSummaries: () => of({items: [{id: '3', name: 'PEA'}]}),
          getPortfolioBrokerSummaries: () => of({items: []}),
        }},
        {provide: AssetsService, useValue: assets},
        {provide: AssetAliasService, useValue: {name: (_: string, n: string) => n}},
        {provide: TranslateService, useValue: {instant: (k: string) => k, getCurrentLang: () => 'en'}},
        {provide: ActivatedRoute, useValue: {queryParamMap: params$}},
        {provide: Router, useValue: router},
      ],
    });
    const c = TestBed.runInInjectionContext(() => new AnalysisCompareComponent()) as unknown as Exposed;
    c.ngOnInit();
    return {c, compare, router, params$, assets};
  }

  it('should wait for two elements, then compare those of the URL', () => {
    const {compare, params$} = setup({a: 'asset:1'});
    expect(compare).not.toHaveBeenCalled();
    params$.next(convertToParamMap({a: 'asset:1', b: 'account:3', period: '6M'}));
    expect(compare).toHaveBeenCalledWith('asset:1', 'account:3', '6M');
    params$.next(convertToParamMap({a: 'asset:1', b: 'account:3', period: '6M', account_id: 'x'}));
    expect(compare).toHaveBeenCalledTimes(1);
    params$.next(convertToParamMap({a: 'asset:1', b: 'account:3', period: 'bad'}));
    expect(compare).toHaveBeenLastCalledWith('asset:1', 'account:3', '1Y');
  });

  it('should not offer the element of the other side, and swap the sides', () => {
    const {c, router} = setup({a: 'asset:1', b: 'account:3'});
    const refs = (side: 'a' | 'b') => c.options()[side].flatMap(g => g.items.map(i => i.ref));
    expect(refs('a')).toEqual(['asset:1', 'asset:2']);
    expect(refs('b')).toEqual(['asset:2', 'account:3']);
    c.swap();
    expect(router.navigate.mock.calls[0][1].queryParams).toEqual({a: 'account:3', b: 'asset:1'});
  });

  it('should download the prices of an asset not held before comparing', () => {
    const {c, compare, params$, assets} = setup({a: 'account:3'});
    const prices = new Subject<unknown[]>();
    assets.getAssetPrices.mockReturnValue(prices);
    params$.next(convertToParamMap({a: 'account:3', b: 'asset:9'}));
    expect(assets.getAssetPrices.mock.calls[0][0]).toBe('9');
    const yearAgo = new Date();
    yearAgo.setFullYear(yearAgo.getFullYear() - 1);
    expect(new Date(assets.getAssetPrices.mock.calls[0][1]).getTime()).toBeLessThan(yearAgo.getTime() - 25 * 864e5);
    expect(c.loading()).toBe(true);
    expect(c.downloading()).toBe('SPY');
    expect(compare).not.toHaveBeenCalled();
    expect(c.options().b.flatMap(g => g.items.map(i => i.ref))).toContain('asset:9');

    prices.error(new Error('provider down'));
    expect(compare).toHaveBeenCalledWith('account:3', 'asset:9', '1Y');
    expect(c.downloading()).toBe('');
    expect(c.loading()).toBe(false);

    params$.next(convertToParamMap({a: 'account:3', b: 'asset:1'}));
    expect(assets.getAssetPrices).toHaveBeenCalledTimes(1);
  });

  it('should show the message of an API error and recover on the next selection', () => {
    const compare = jest.fn().mockReturnValueOnce(throwError(() => ({error: {message: 'compare-not-found'}}))).mockReturnValue(of({points: []}));
    const {c, params$} = setup({a: 'asset:9', b: 'asset:1'}, compare);
    expect(c.errorKey()).toBe('analysis.errors.compare-not-found');
    params$.next(convertToParamMap({a: 'asset:2', b: 'asset:1'}));
    expect(c.errorKey()).toBeNull();
  });

  it('should format a difference with its sign, percentages in points', () => {
    const {c} = setup({});
    expect(c.value(0.1234, 'percent', true)).toBe('+12.34 pts');
    expect(c.value(-0.1, 'percent', true)).toBe('-10 pts');
    expect(c.value(1.2, 'number')).toBe('1.20');
    expect(c.value(null, 'money', true)).toBe('—');
  });
});

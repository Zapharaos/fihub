import {EMPTY_VIEW_FILTER, filterCount, NO_ACCOUNT, viewScope} from './view-filter';

describe('viewScope', () => {
  const accounts = [{id: 'a1', brokerId: 'b1'}, {id: 'a2', brokerId: 'b1'}, {id: 'a3', brokerId: 'b2'}];

  it('keeps the scope without account or broker exclusion', () => {
    expect(viewScope(accounts, ['a1'], undefined, EMPTY_VIEW_FILTER)).toEqual({accountIds: ['a1'], brokerIds: undefined, excludeAssetIds: undefined, empty: false});
    expect(viewScope(accounts, undefined, undefined, {...EMPTY_VIEW_FILTER, assets: ['x']}).excludeAssetIds).toEqual(['x']);
  });

  it('leaves out the excluded accounts and the accounts of the excluded brokers', () => {
    expect(viewScope(accounts, undefined, undefined, {accounts: ['a3'], brokers: [], assets: []}).accountIds).toEqual(['a1', 'a2']);
    expect(viewScope(accounts, undefined, undefined, {accounts: [], brokers: ['b1'], assets: []}).accountIds).toEqual(['a3']);
  });

  it('flags a view without any account', () => {
    const scope = viewScope(accounts, undefined, undefined, {accounts: ['a3'], brokers: ['b1'], assets: []});
    expect(scope.empty).toBe(true);
    expect(scope.accountIds).toEqual([NO_ACCOUNT]);
  });

  it('counts the excluded elements', () => {
    expect(filterCount({accounts: ['a'], brokers: ['b'], assets: ['c', 'd']})).toBe(4);
  });
});

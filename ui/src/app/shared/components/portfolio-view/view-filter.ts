/** Elements left out of the current view only (not saved, not applied elsewhere). */
export interface ViewFilter {
  accounts: string[];
  brokers: string[];
  assets: string[];
}

/** Account id matching no account. */
export const NO_ACCOUNT = '00000000-0000-0000-0000-000000000000';

export const EMPTY_VIEW_FILTER: ViewFilter = {accounts: [], brokers: [], assets: []};

/** An account of the scope, as known by the filters. */
export interface ViewAccount {
  id: string;
  brokerId: string;
}

/** What a page loads: the accounts and assets of the view and the selected period. */
export interface ViewQuery {
  /** Accounts to read (undefined: the whole scope). */
  accountIds?: string[];
  brokerIds?: string[];
  excludeAssetIds?: string[];
  /** Calendar days of the period (undefined: open bound). */
  from?: string;
  to?: string;
  /** Every account of the scope is left out: nothing to show. */
  empty: boolean;
}

/** Number of elements left out. */
export function filterCount(f: ViewFilter): number {
  return f.accounts.length + f.brokers.length + f.assets.length;
}

/**
 * Accounts and assets of a view: without account / broker exclusion the scope is kept as is (undefined), else the
 * accounts of the scope which are neither excluded nor held by an excluded broker.
 */
export function viewScope(accounts: ViewAccount[], scopeAccountIds: string[] | undefined, scopeBrokerIds: string[] | undefined,
                          filter: ViewFilter): Pick<ViewQuery, 'accountIds' | 'brokerIds' | 'excludeAssetIds' | 'empty'> {
  const excludeAssetIds = filter.assets.length ? filter.assets : undefined;
  if (!filter.accounts.length && !filter.brokers.length) {
    return {accountIds: scopeAccountIds, brokerIds: scopeBrokerIds, excludeAssetIds, empty: false};
  }
  const kept = accounts.filter(a => !filter.accounts.includes(a.id) && !filter.brokers.includes(a.brokerId)).map(a => a.id);
  // an empty account list means "every account" to the API: an unknown id reads nothing instead
  return {accountIds: kept.length ? kept : [NO_ACCOUNT], brokerIds: scopeBrokerIds, excludeAssetIds, empty: kept.length === 0};
}

import {BehaviorSubject, of} from 'rxjs';
import {Params} from '@angular/router';
import {ListComponent} from './list.component';

describe('Transactions ListComponent', () => {
  let queryParams$: BehaviorSubject<Params>;
  let router: { navigate: jest.Mock };
  let brokerImageService: { getAccountsWithImages: jest.Mock, cacheImagesAndGetTransactionsWithImages: jest.Mock };
  let transactionsService: { getTransactionStats: jest.Mock, deleteTransaction: jest.Mock };
  let spendingService: { listSpendingCategories: jest.Mock, setPaymentCategory: jest.Mock, createSpendingRule: jest.Mock };
  let component: ListComponent;

  const createComponent = (params: Params = {}) => {
    queryParams$ = new BehaviorSubject<Params>(params);
    router = {navigate: jest.fn().mockResolvedValue(true)};
    brokerImageService = {
      getAccountsWithImages: jest.fn().mockReturnValue(of([
        {id: 'acc1', name: 'PEA', type: 'bank', broker: {id: 'b1', name: 'Broker 1'}},
        {id: 'acc2', name: 'CTO', broker: {id: 'b1', name: 'Broker 1'}},
      ])),
      cacheImagesAndGetTransactionsWithImages: jest.fn().mockReturnValue(of({
        items: [{id: 't1', asset: {id: 'a1', symbol: 'BTC'}}], total: 42, page: 1, pageSize: 25,
      })),
    };
    transactionsService = {
      getTransactionStats: jest.fn().mockReturnValue(of({currency: 'EUR', totals: {transaction_count: 42}})),
      deleteTransaction: jest.fn().mockReturnValue(of({})),
    };
    spendingService = {
      listSpendingCategories: jest.fn().mockReturnValue(of([{id: 'c1', name: 'Pets'}])),
      setPaymentCategory: jest.fn().mockReturnValue(of({})),
      createSpendingRule: jest.fn().mockReturnValue(of({})),
    };
    const destroyRef = {onDestroy: jest.fn()};
    const translateService = {getCurrentLang: () => 'fr', instant: (key: string) => key};
    const notificationService = {showToastError: jest.fn(), showToastWarn: jest.fn(), showToastSuccess: jest.fn()};
    const confirmService = {showDeleteConfirmation: jest.fn((p: {accept: () => void}) => p.accept())};
    component = new ListComponent(
      notificationService as never,
      brokerImageService as never,
      transactionsService as never,
      {} as never,
      confirmService as never,
      router as never,
      {queryParams: queryParams$.asObservable()} as never,
      destroyRef as never,
      translateService as never,
      spendingService as never,
    );
    component.ngOnInit();
  };

  it('should load the page described by the query params', () => {
    createComponent({page: '2', type: ['BUY', 'SELL'], broker_id: 'b1', account_id: ['acc1', 'acc2'], asset_id: 'a1', from: '2026-01-01', to: '2026-01-31'});

    expect(brokerImageService.cacheImagesAndGetTransactionsWithImages).toHaveBeenCalledWith(expect.objectContaining({
      page: 2, pageSize: 25, brokerId: ['b1'], accountId: ['acc1', 'acc2'], assetId: ['a1'], type: ['BUY', 'SELL'],
      from: '2026-01-01T00:00:00Z', to: '2026-01-31T23:59:59Z', sort: '-date',
    }));
    expect(transactionsService.getTransactionStats).toHaveBeenCalledWith(['b1'], ['acc1', 'acc2'], undefined, '2026-01-01T00:00:00Z', '2026-01-31T23:59:59Z');
    expect(component.totalRecords).toBe(42);
    expect(component.first).toBe(25);
    expect(component.brokers.map(b => b.id)).toEqual(['b1']);
    expect(component.chips.length).toBe(7);
    expect(component.chipLabel({key: 'accountIds', value: 'acc2'})).toBe('CTO');
    expect(component.chipLabel({key: 'assetIds', value: 'a1'})).toBe('BTC');
  });

  it('should reload when the query params change, and the stats only when their filters change', () => {
    createComponent();
    queryParams$.next({search: 'apple'});
    expect(brokerImageService.cacheImagesAndGetTransactionsWithImages).toHaveBeenLastCalledWith(expect.objectContaining({search: 'apple'}));
    expect(transactionsService.getTransactionStats).toHaveBeenCalledTimes(1);
    queryParams$.next({account_id: 'acc1'});
    expect(transactionsService.getTransactionStats).toHaveBeenCalledTimes(2);
  });

  it('should categorize a payment without category, then refresh the page in place', () => {
    createComponent({category_id: ['none', 'c1'], page: '2'});
    expect(component.categoryFilters.map(c => c.id)).toEqual(['none', 'c1']);
    expect(component.chips.map(c => component.chipLabel(c))).toEqual(['spending.uncategorized', 'Pets']);
    // it was the only one of the last page
    brokerImageService.cacheImagesAndGetTransactionsWithImages.mockReturnValue(of({items: [], total: 25, page: 2, pageSize: 25}));
    component.setCategory({id: 't1'} as never, 'c1');
    expect(spendingService.setPaymentCategory).toHaveBeenCalledWith('t1', {category_id: 'c1'});
    expect(router.navigate).toHaveBeenLastCalledWith([], expect.objectContaining({queryParams: {category_id: ['none', 'c1']}}));
  });

  it('should offer a rule only when the counterparty has other payments', () => {
    createComponent();
    const payment = (id: string, counterparty_name: string, spending_category_id?: string) => ({id, counterparty_name, spending_category_id, account: {type: 'bank'}, transaction_type: 'WITHDRAWAL'});
    const [rent, rent2, vet, vet2] = [payment('t1', 'Landlord'), payment('t2', 'Landlord'), payment('t3', 'Vet'), payment('t4', 'Vet', 'c1')];
    component.transactions = [rent, rent2, vet, vet2] as never;
    component.setCategory(rent as never, 'c1');
    expect(component.ruleOffer).toEqual({name: 'Landlord', categoryId: 'c1', category: 'Pets'});
    component.createRule(component.ruleOffer!);
    expect(spendingService.createSpendingRule).toHaveBeenCalledWith({pattern: 'Landlord', category_id: 'c1'});
    component.transactions = [rent, rent2, vet, vet2] as never;
    component.setCategory(vet as never, 'c1');
    expect(component.ruleOffer).toBeUndefined();
  });

  it('should write the drawer filters to the query params', () => {
    createComponent({page: '3'});
    component.onDrawerChange({...component.filters, types: ['DIVIDEND', 'INTEREST'], page: 1});
    expect(router.navigate).toHaveBeenCalledWith([], expect.objectContaining({
      queryParams: {type: ['DIVIDEND', 'INTEREST']},
      replaceUrl: true,
    }));
  });

  it('should remove a chip and clear every filter', () => {
    createComponent({page_size: '50', search: 'x', type: ['FEE', 'BUY']});
    expect(component.filterCount).toBe(3);
    component.removeChip({key: 'types', value: 'FEE'});
    expect(router.navigate).toHaveBeenLastCalledWith([], expect.objectContaining({queryParams: {page_size: '50', search: 'x', type: ['BUY']}}));
    component.clearFilters();
    expect(router.navigate).toHaveBeenLastCalledWith([], expect.objectContaining({queryParams: {page_size: '50'}}));
  });

  it('should write pagination and sort from the lazy table', () => {
    createComponent();
    // Initial lazy load matching the current state: no navigation
    component.onLazyLoad({first: 0, rows: 25, sortField: 'date', sortOrder: -1});
    expect(router.navigate).not.toHaveBeenCalled();

    component.onLazyLoad({first: 50, rows: 25, sortField: 'date', sortOrder: -1});
    expect(router.navigate).toHaveBeenLastCalledWith([], expect.objectContaining({queryParams: {page: '3'}}));

    component.onLazyLoad({first: 50, rows: 25, sortField: 'price', sortOrder: 1});
    expect(router.navigate).toHaveBeenLastCalledWith([], expect.objectContaining({queryParams: {sort: 'price'}}));
  });

  it('should open the detail on row click and reload after a delete from the row menu', () => {
    createComponent();
    const transaction = component.transactions[0];
    component.open(transaction);
    expect(router.navigate).toHaveBeenCalledWith(['/dashboard/transactions', 't1']);

    const deleteItem = component.rowMenu(transaction).find(i => i.icon === 'pi pi-trash');
    deleteItem?.command?.({} as never);
    expect(transactionsService.deleteTransaction).toHaveBeenCalledWith('t1');
    expect(brokerImageService.cacheImagesAndGetTransactionsWithImages).toHaveBeenCalledTimes(2);
  });
});

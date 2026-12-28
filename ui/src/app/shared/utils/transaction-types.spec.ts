import {ModelsTransaction} from '@core/api';
import {needsCategory} from '@modules/dashboard/spending/spending-utils';
import {isCashMovement, transactionTitle} from './transaction-types';

describe('transactions in a list', () => {
  const eur = {type: 'cash', symbol: 'EUR'} as ModelsTransaction['asset'];

  it('should name a cash movement after its counterparty, else its notes', () => {
    expect(transactionTitle({asset: eur, currency: 'EUR', counterparty_name: 'Shop', notes: 'CARD 12'})).toBe('Shop');
    expect(transactionTitle({asset: eur, currency: 'EUR', notes: 'CARD 12'})).toBe('CARD 12');
    expect(transactionTitle({asset: eur, currency: 'EUR'})).toBe('EUR');
  });

  it('should keep the asset of an investment, a currency bought with another included', () => {
    const stock = {asset: {type: 'stock', symbol: 'AAPL'}, currency: 'USD', notes: 'first buy'} as ModelsTransaction;
    expect(isCashMovement(stock)).toBe(false);
    expect(transactionTitle(stock)).toBe('AAPL');
    expect(isCashMovement({asset: eur, currency: 'USD'})).toBe(false);
  });

  it('should only ask a category for the money spent from a bank account', () => {
    const payment = {account: {type: 'bank'}, transaction_type: 'WITHDRAWAL'} as ModelsTransaction;
    expect(needsCategory(payment)).toBe(true);
    expect(needsCategory({...payment, spending_category_id: 'c1'})).toBe(false);
    expect(needsCategory({...payment, transaction_type: 'DEPOSIT'})).toBe(false);
    expect(needsCategory({...payment, account: {type: 'pea'}} as ModelsTransaction)).toBe(false);
  });
});

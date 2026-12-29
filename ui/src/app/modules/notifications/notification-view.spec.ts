import {toNotificationView} from './notification-view';

describe('toNotificationView', () => {
  it('maps known types to keys and params', () => {
    const v = toNotificationView({type: 'broker_linked', data: {broker_name: 'DEGIRO'}});
    expect(v.titleKey).toBe('notifications.types.broker-linked.title');
    expect(v.bodyKey).toBe('notifications.types.broker-linked.body');
    expect(v.params).toEqual({broker_name: 'DEGIRO'});
    expect(v.tone).toBe('success');
  });

  it('maps the new device login with user agent and ip', () => {
    const v = toNotificationView({type: 'login_new_device', data: {user_agent: 'UA', ip_address: '1.2.3.4'}});
    expect(v.params).toEqual({user_agent: 'UA', ip_address: '1.2.3.4'});
    expect(v.tone).toBe('warn');
  });

  it('maps the synchronization outcomes', () => {
    const done = toNotificationView({type: 'sync_completed', data: {account_name: 'Cold', imported: '3'}});
    expect(done.titleKey).toBe('notifications.types.sync-completed.title');
    expect(done.params).toEqual({account_name: 'Cold', imported: '3'});
    expect(done.tone).toBe('success');
    const failed = toNotificationView({type: 'sync_failed', data: {account_name: 'Cold', error_code: 'x'}});
    expect(failed.bodyKey).toBe('notifications.types.sync-failed.body');
    expect(failed.params).toEqual({account_name: 'Cold'});
    expect(failed.tone).toBe('warn');
  });

  it('falls back on unknown types without data', () => {
    const v = toNotificationView({type: 'whatever'});
    expect(v.titleKey).toBe('notifications.types.unknown.title');
    expect(v.icon).toBe('pi-bell');
  });

  it('maps the bank consent reminders', () => {
    const expiring = toNotificationView({type: 'bank_consent_expiring', data: {connectionId: 'c1', bankName: 'BNP', validUntil: '2026-12-31', daysLeft: 7, threshold: 7}} as never);
    expect(expiring.titleKey).toBe('notifications.types.bank-consent-expiring.title');
    expect(expiring.params).toEqual({bankName: 'BNP', daysLeft: '7', validUntil: '2026-12-31'});
    expect(expiring.tone).toBe('warn');
    const expired = toNotificationView({type: 'bank_consent_expired', data: {connectionId: 'c1', bankName: 'BNP', validUntil: '2026-12-31'}} as never);
    expect(expired.bodyKey).toBe('notifications.types.bank-consent-expired.body');
    expect(expired.params).toEqual({bankName: 'BNP', validUntil: '2026-12-31'});
  });

  it('maps the alerts', () => {
    const down = toNotificationView({type: 'price_provider_down', data: {provider: 'Yahoo Finance', since: '2026-12-08'}});
    expect(down.titleKey).toBe('notifications.types.price-provider-down.title');
    expect(down.params).toEqual({provider: 'Yahoo Finance', since: '2026-12-08'});
    const move = toNotificationView({type: 'alert_strong_move', data: {target: 'asset', change_percent: '-7.5', threshold: 5, symbol: 'CW8', name: 'MSCI World', date: '2026-12-08'}});
    expect(move.titleKey).toBe('notifications.types.alert-strong-move-asset.title');
    expect(move.params).toMatchObject({change_percent: '-7.5', threshold: '5', symbol: 'CW8'});
    expect(move.icon).toBe('pi-arrow-down-right');
    expect(toNotificationView({type: 'alert_strong_move', data: {change_percent: '6'}}).titleKey).toBe('notifications.types.alert-strong-move-portfolio.title');
    expect(toNotificationView({type: 'alert_sync_broken', data: {account_name: 'A', failures: 3}}).params).toEqual({account_name: 'A', failures: '3'});
    expect(toNotificationView({type: 'alert_missing_price', data: {symbol: 'X', last_close: '2026-11-01'}}).params['name']).toBe('X');
    expect(toNotificationView({type: 'alert_consent_expiring', data: {account_name: 'B', expires_at: '2026-12-20'}}).bodyKey)
      .toBe('notifications.types.alert-consent-expiring.body');
  });

  it('should link a split to the prefilled transaction form', () => {
    const split = toNotificationView({type: 'alert_split', data: {account_id: 'acc1', account_name: 'PEA', asset_id: 'a1',
      symbol: 'NVDA', name: '', ratio: '10:1', held: '10', quantity: '90', date: '2024-06-10'}});
    expect(split.params).toMatchObject({name: 'NVDA', ratio: '10:1', quantity: '90'});
    expect(split.link).toEqual({path: '/dashboard/transactions/add',
      query: {account_id: 'acc1', type: 'SPLIT', asset_id: 'a1', date: '2024-06-10', quantity: '90'}});
  });

  it('should map the critical analysis signals, with the asset when the signal has one', () => {
    const asset = toNotificationView({type: 'analysis_signal_critical', data: {rule: 'deep_drawdown',
      title_key: 'analysis.signals.deep_drawdown.title', params: {symbol: 'AIR.PA', drawdown: -0.423}, date: '2026-12-10'}});
    expect(asset.titleKey).toBe('analysis.signals.deep_drawdown.title');
    expect(asset.bodyKey).toBe('analysis.signals.deep_drawdown.description');
    expect(asset.params['symbol']).toBe('AIR.PA');
    expect(asset.params['drawdown']).toContain('42.3');
    expect(asset.link?.path).toBe('/dashboard/analysis/signals');
    expect(toNotificationView({type: 'analysis_signal_critical', data: {rule: 'idle_cash'}}).titleKey)
      .toBe('notifications.types.analysis-signal-critical.title');
  });

  it('should map the portfolio recaps, with a dash for a missing mover', () => {
    const recap = toNotificationView({type: 'portfolio_recap_weekly', data: {
      value: 1260, currency: 'EUR', change: -60, change_percent: -5, from: '2027-01-25', to: '2027-01-31',
      best: {symbol: 'AAA', change_percent: 10},
    }});
    expect(recap.titleKey).toBe('notifications.types.recap-weekly.title');
    expect(recap.tone).toBe('info');
    expect(recap.params).toEqual({value: '1260', currency: 'EUR', change: '-60', change_percent: '-5',
      from: '2027-01-25', to: '2027-01-31', best: 'AAA (10 %)', worst: '-'});    expect(recap.link).toEqual({path: '/dashboard', query: {period: '7D'}});
    expect(toNotificationView({type: 'portfolio_recap_yearly', data: {}}).link?.query).toEqual({period: '1Y'});
  });

  it('names the category of a budget alert', () => {
    const data = {category: 'Groceries', category_key: 'groceries', month: '2026-02', spent: '80.5', budget: '100', currency: 'EUR', percent: 80};
    const v = toNotificationView({type: 'alert_budget', data}, 'en', key => `<${key}>`);
    expect(v.params).toEqual({category: '<spending.category.groceries>', spent: '€80.50', budget: '€100.00', percent: '80', month: 'February 2026'});
    expect(v.link?.path).toBe('/dashboard/cash-flow/2026-02');
    expect(toNotificationView({type: 'alert_budget', data: {...data, category: 'Pets', category_key: undefined}}).params['category']).toBe('Pets');
  });
});

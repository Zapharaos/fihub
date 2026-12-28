import {FormBuilder} from '@angular/forms';
import {of} from 'rxjs';
import {BrokerDetailsDialogComponent} from './broker-details-dialog.component';

describe('BrokerDetailsDialogComponent', () => {
  const service = {listUserBrokers: jest.fn(), getBroker: jest.fn(), updateUserBroker: jest.fn(() => of([]))};
  const open = (brokerId: string) => {
    const component = new BrokerDetailsDialogComponent(new FormBuilder(), service as never, {showToastSuccess: jest.fn()} as never);
    component.brokerId = brokerId;
    component.visible = true;
    component.ngOnChanges();
    return component;
  };
  beforeEach(() => {
    jest.clearAllMocks();
    service.listUserBrokers.mockReturnValue(of([{broker: {id: 'b1', name: 'Bank', country: 'DE'}, details: {country: '', address: 'Mine'}}]));
    service.getBroker.mockReturnValue(of({id: 'b2', name: 'Other'}));
  });

  it('saves the details of the user, not the ones of the administrator', () => {
    const component = open('b1');
    expect(component['form'].getRawValue()).toEqual({legal_name: '', address: 'Mine', country: '', website: ''});
    component['form'].patchValue({country: 'LU'});
    component.submit();
    expect(service.updateUserBroker).toHaveBeenCalledWith('b1', {legal_name: '', address: 'Mine', country: 'LU', website: ''});
    expect(component.visible).toBe(false);
  });

  it('opens a broker that is not in the list of the user, and refuses an invalid country', () => {
    const component = open('b2');
    expect(component['broker']()?.name).toBe('Other');
    component['form'].patchValue({country: '1'});
    component.submit();
    expect(service.updateUserBroker).not.toHaveBeenCalled();
  });
});

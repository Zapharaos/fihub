import {FormBuilder} from '@angular/forms';
import {AccountFormDialogComponent} from './account-form-dialog.component';

describe('AccountFormDialogComponent', () => {
  const input = (account: object, number: string) => {
    const component = new AccountFormDialogComponent(new FormBuilder(), {} as never, {} as never);
    component.account = {id: 'a1', name: 'Main', ...account} as never;
    component.patchForm();
    const shown = component.form.value.external_ref;
    component.form.patchValue({external_ref: number});
    return {shown, ...component.buildInput()};
  };

  it('edits the IBAN of an account linked to a bank and keeps its technical reference', () => {
    expect(input({bank_connection_id: 'c1', external_ref: 'uid', iban: 'FR76'}, 'DE89')).toMatchObject({shown: 'FR76', external_ref: 'uid', iban: 'DE89'});
  });

  it('edits the reference of the other accounts', () => {
    const result = input({external_ref: 'REF'}, 'NEW');
    expect(result).toMatchObject({shown: 'REF', external_ref: 'NEW'});
    expect(result.iban).toBeUndefined();
  });
});

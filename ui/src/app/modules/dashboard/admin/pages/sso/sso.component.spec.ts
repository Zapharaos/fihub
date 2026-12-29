import {of} from 'rxjs';
import {AdminService, AuthService, ModelsAuthConfig, ModelsOIDCSettings} from '@core/api';
import {NotificationService} from '@shared/services/notification.service';
import {AdminSsoComponent} from './sso.component';

describe('AdminSsoComponent', () => {
  function setup(settings: ModelsOIDCSettings, config: ModelsAuthConfig) {
    const admin = {getOIDCSettings: () => of(settings), setOIDCSettings: jest.fn(() => of(settings))};
    const component = new AdminSsoComponent(
      admin as unknown as AdminService,
      {authConfig: () => of(config)} as unknown as AuthService,
      {showToastSuccess: jest.fn()} as unknown as NotificationService,
    );
    component.ngOnInit();
    return {component, admin};
  }

  it('follows the signup setting until it has its own, and does not save the followed value', () => {
    const {component, admin} = setup({}, {signup_enabled: true});
    expect(component['signupEnabled']()).toBe(true);
    component['save']();
    expect(admin.setOIDCSettings).toHaveBeenCalledWith(expect.not.objectContaining({signup_enabled: expect.anything()}));
  });

  it('uses its own setting, except when the configuration locks signups', () => {
    expect(setup({signup_enabled: true}, {signup_enabled: false}).component['signupEnabled']()).toBe(true);
    expect(setup({signup_enabled: false}, {signup_enabled: true}).component['signupEnabled']()).toBe(false);
    expect(setup({signup_enabled: true}, {signup_enabled: false, signup_locked: true}).component['signupEnabled']()).toBe(false);
  });
});

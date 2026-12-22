import {TestBed} from '@angular/core/testing';
import {ActivatedRoute, convertToParamMap, Router} from '@angular/router';
import {of} from 'rxjs';
import {AuthService as AuthApiService} from '@core/api';
import {AuthService} from '@core/services/auth.service';
import {LoginService} from '@modules/auth/services/login.service';
import {NotificationService} from '@shared/services/notification.service';
import {LoginComponent} from './login.component';

describe('LoginComponent', () => {
  const create = (fragment: string | null) => {
    const router = {navigate: jest.fn()};
    TestBed.configureTestingModule({providers: [
      LoginComponent,
      {provide: ActivatedRoute, useValue: {snapshot: {fragment, queryParamMap: convertToParamMap({})}}},
      {provide: AuthApiService, useValue: {authConfig: () => of({})}},
      {provide: Router, useValue: router},
      {provide: AuthService, useValue: {}},
      {provide: LoginService, useValue: {}},
      {provide: NotificationService, useValue: {}},
    ]});
    const component = TestBed.inject(LoginComponent);
    component.ngOnInit();
    return {challenge: component['challengeToken'](), router};
  };

  it('asks for the two-factor code of a single sign-on login, and drops the challenge from the address', () => {
    const {challenge, router} = create('sso_challenge=a-b_c');
    expect(challenge).toBe('a-b_c');
    expect(router.navigate).toHaveBeenCalledWith([], {replaceUrl: true});
  });

  it('shows the login form otherwise', () => {
    const {challenge, router} = create(null);
    expect(challenge).toBeNull();
    expect(router.navigate).not.toHaveBeenCalled();
  });
});

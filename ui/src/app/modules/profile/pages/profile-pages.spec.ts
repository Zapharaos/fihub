import {TestBed} from '@angular/core/testing';
import {of} from 'rxjs';
import {MCPService} from '@core/api';
import {NotificationService} from '@shared/services/notification.service';
import {describeUserAgent} from './sessions.component';
import {McpComponent, mcpTokenStatus} from './mcp.component';

describe('describeUserAgent', () => {
  it('summarizes browser and OS', () => {
    expect(describeUserAgent('Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0 Safari/537.36')).toBe('Chrome · Windows');
    expect(describeUserAgent('Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Safari/604.1')).toBe('Safari · iOS');
  });
  it('handles empty', () => {
    expect(describeUserAgent('')).toBe('—');
    expect(describeUserAgent(undefined)).toBe('—');
  });
});

describe('mcpTokenStatus', () => {
  const now = Date.parse('2026-12-08T00:00:00Z');
  it('detects revoked, expired and active', () => {
    expect(mcpTokenStatus({revoked_at: '2026-12-01T00:00:00Z'}, now)).toBe('revoked');
    expect(mcpTokenStatus({expires_at: '2026-12-07T00:00:00Z'}, now)).toBe('expired');
    expect(mcpTokenStatus({expires_at: '2027-01-01T00:00:00Z'}, now)).toBe('active');
    expect(mcpTokenStatus({}, now)).toBe('active');
  });
});

describe('McpComponent', () => {
  it.each([[null, 0], [0, 0], [30, 30]])('creates a token expiring in %s days as %s', (typed, sent) => {
    const api = {createMCPToken: jest.fn().mockReturnValue(of({})), listMCPTokens: jest.fn().mockReturnValue(of([]))};
    TestBed.configureTestingModule({providers: [
      {provide: MCPService, useValue: api}, {provide: NotificationService, useValue: {}},
    ]});
    const component = TestBed.runInInjectionContext(() => new McpComponent());
    component['name'] = 'Claude';
    component['expiresDays'] = typed;
    component['create']();
    expect(api.createMCPToken).toHaveBeenCalledWith({name: 'Claude', expires_days: sent});
  });
});

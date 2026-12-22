import {TestBed} from '@angular/core/testing';
import {of} from 'rxjs';
import {BASE_PATH, MCPService} from '@core/api';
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
      {provide: MCPService, useValue: api}, {provide: NotificationService, useValue: {}}, {provide: BASE_PATH, useValue: ''},
    ]});
    const component = TestBed.runInInjectionContext(() => new McpComponent());
    component['name'] = 'Claude';
    component['expiresDays'] = typed;
    component['create']();
    expect(api.createMCPToken).toHaveBeenCalledWith({name: 'Claude', expires_days: sent});
  });

  it('adds up the calls of every tool of a token', () => {
    TestBed.configureTestingModule({providers: [
      {provide: MCPService, useValue: {}}, {provide: NotificationService, useValue: {}}, {provide: BASE_PATH, useValue: ''},
    ]});
    const component = TestBed.runInInjectionContext(() => new McpComponent());
    expect(component['usageTotals']({usage: [{tool: 'a', calls: 5, today: 2}, {tool: 'b', calls: 1, today: 0}]})).toEqual({today: 2, month: 6});
    expect(component['usageTotals']({})).toEqual({today: 0, month: 0});
  });

  it('gives every client the address of the MCP server and the new token', () => {
    TestBed.configureTestingModule({providers: [
      {provide: MCPService, useValue: {}}, {provide: NotificationService, useValue: {}}, {provide: BASE_PATH, useValue: 'https://fihub.test'},
    ]});
    const component = TestBed.runInInjectionContext(() => new McpComponent());
    component['created'].set({token: 'fihub_mcp_new'});
    const configs = component['clients']().map((client) => client.config);
    expect(configs).toHaveLength(3);
    for (const config of configs) {
      expect(config).toContain('https://fihub.test/api/v1/mcp');
      expect(config).toContain('Bearer fihub_mcp_new');
    }
  });
});

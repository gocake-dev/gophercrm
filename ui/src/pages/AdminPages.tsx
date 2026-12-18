import React, { useCallback, useEffect, useState } from 'react';
import { api, User } from '../api/client';
import { ScaffoldResource } from '../components/ScaffoldResource';
import { Alert, Badge, Button, Card, DataTable, Modal } from '../components/ui';

export const UsersPage: React.FC = () => {
  const [users, setUsers] = useState<User[]>([]);
  const [error, setError] = useState('');
  const [banner, setBanner] = useState('');
  const [roleDrafts, setRoleDrafts] = useState<Record<number, string>>({});

  const load = useCallback(async () => {
    setError('');
    try {
      const res = await api.get<{ users: User[] }>('/users');
      setUsers(res.users ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load users');
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const changeRole = async (u: User) => {
    const nextRole = (roleDrafts[u.id] ?? u.role).trim();
    setError('');
    try {
      await api.patch(`/users/${u.id}/role`, { role: nextRole });
      setBanner(`Updated role for ${u.email} to ${nextRole}.`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update role');
    }
  };

  const toggleActive = async (u: User) => {
    setError('');
    try {
      await api.patch(`/users/${u.id}/active`, { is_active: !u.is_active });
      setBanner(`${u.email} is now ${!u.is_active ? 'active' : 'inactive'}.`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update status');
    }
  };

  return (
    <div>
      <h1>Users</h1>
      {banner && <Alert variant="success">{banner}</Alert>}
      {error && <Alert variant="error">{error}</Alert>}
      <Card>
        <DataTable<User>
          rows={users}
          getRowKey={(u) => u.id}
          getRowTestId={(u) => `user-row-${u.id}`}
          emptyText="No users found."
          columns={[
            { key: 'name', label: 'Name' },
            { key: 'email', label: 'Email' },
            {
              key: 'role',
              label: 'Role',
              render: (u) => (
                <div className="row" style={{ flexWrap: 'nowrap' }}>
                  <input
                    aria-label={`Role for ${u.email}`}
                    style={{ width: 130 }}
                    value={roleDrafts[u.id] ?? u.role}
                    onChange={(e) => setRoleDrafts((p) => ({ ...p, [u.id]: e.target.value }))}
                  />
                  <Button size="sm" onClick={() => void changeRole(u)}>Save Role</Button>
                </div>
              ),
            },
            {
              key: 'is_active',
              label: 'Status',
              render: (u) => <Badge variant={u.is_active ? 'success' : 'danger'}>{u.is_active ? 'Active' : 'Inactive'}</Badge>,
            },
          ]}
          renderActions={(u) => (
            <Button size="sm" onClick={() => void toggleActive(u)}>
              {u.is_active ? 'Deactivate' : 'Activate'}
            </Button>
          )}
        />
      </Card>
    </div>
  );
};

interface CustomRole {
  id: number;
  name: string;
  description: string;
  permissions_json: string;
}

export const RolesPage: React.FC = () => (
  <ScaffoldResource<CustomRole>
    title="Custom Roles"
    singular="Role"
    endpoint="/roles"
    listKey="roles"
    permPrefix="roles"
    columns={[
      { key: 'name', label: 'Name' },
      { key: 'description', label: 'Description' },
      { key: 'permissions_json', label: 'Permissions JSON' },
    ]}
    fields={[
      { name: 'name', label: 'Role Name', required: true },
      { name: 'description', label: 'Description' },
      { name: 'permissions_json', label: 'Permissions JSON', type: 'textarea', defaultValue: '{"leads.index":"all","leads.view":"all"}' },
    ]}
  />
);

interface AuditLog {
  id: number;
  category: string;
  action: string;
  actor_id?: number;
  target_user_id?: number;
  details_json: string;
  created_at: string;
}

export const AuditLogsPage: React.FC = () => {
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [error, setError] = useState('');

  useEffect(() => {
    api.get<{ audit_logs: AuditLog[] }>('/audit-logs')
      .then((res) => setLogs(res.audit_logs ?? []))
      .catch((err) => setError(err instanceof Error ? err.message : 'Failed to load audit logs'));
  }, []);

  return (
    <div>
      <h1>Audit Logs</h1>
      {error && <Alert variant="error">{error}</Alert>}
      <Card>
        <DataTable<AuditLog>
          rows={logs}
          getRowKey={(l) => l.id}
          emptyText="No audit events recorded yet."
          columns={[
            { key: 'category', label: 'Category', render: (l) => <Badge>{l.category}</Badge> },
            { key: 'action', label: 'Action' },
            { key: 'details_json', label: 'Details', render: (l) => <code>{l.details_json}</code> },
            { key: 'created_at', label: 'Created', render: (l) => <span className="muted">{l.created_at}</span> },
          ]}
        />
      </Card>
    </div>
  );
};

interface APIKeyRec {
  ID: number;
  ExpiresAt: string;
  Metadata?: { name?: string };
}

export const APIKeysPage: React.FC = () => {
  const [keys, setKeys] = useState<APIKeyRec[]>([]);
  const [name, setName] = useState('');
  const [createdToken, setCreatedToken] = useState('');
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    const res = await api.get<{ api_keys: APIKeyRec[] }>('/api-keys');
    setKeys(res.api_keys ?? []);
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const createKey = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setCreatedToken('');
    try {
      const res = await api.post<{ token: string }>('/api-keys', { name: name.trim(), expires_in_days: 90 });
      setCreatedToken(res.token);
      setName('');
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create API key');
    }
  };

  const revokeKey = async (id: number) => {
    await api.delete(`/api-keys/${id}`);
    await load();
  };

  return (
    <div>
      <h1>API Keys</h1>
      {error && <Alert variant="error">{error}</Alert>}
      {createdToken && (
        <Alert variant="success" data-testid="created-api-key">
          New API key (shown once): <code>{createdToken}</code>
        </Alert>
      )}
      <Card>
        <form onSubmit={createKey} className="row">
          <input placeholder="Key name (e.g. CI Sync)" aria-label="API key name" value={name} onChange={(e) => setName(e.target.value)} required style={{ maxWidth: 280 }} />
          <Button type="submit" variant="primary">Create API Key</Button>
        </form>
      </Card>
      <Card>
        <DataTable<APIKeyRec>
          rows={keys}
          getRowKey={(k) => k.ID}
          emptyText="No active API keys."
          columns={[
            { key: 'ID', label: 'ID', render: (k) => `#${k.ID}` },
            { key: 'name', label: 'Name', render: (k) => k.Metadata?.name ?? 'Unnamed' },
            { key: 'ExpiresAt', label: 'Expires', render: (k) => <span className="muted">{k.ExpiresAt}</span> },
          ]}
          renderActions={(k) => (
            <Button size="sm" variant="danger" onClick={() => void revokeKey(k.ID)}>Revoke</Button>
          )}
        />
      </Card>
    </div>
  );
};

interface Webhook {
  id: number;
  name: string;
  url: string;
  events_json: string;
  is_active: boolean;
}

interface WebhookDelivery {
  id: number;
  event: string;
  status: 'pending' | 'delivered' | 'failed';
  status_code: number;
  attempts: number;
  last_error: string;
  created_at: string;
}

/** The events a webhook may subscribe to; the API lists them with a webhook's deliveries. */
const WEBHOOK_EVENTS = [
  'lead.created',
  'lead.converted',
  'customer.created',
  'deal.created',
  'deal.stage_changed',
  'ticket.created',
  'quote.sent',
  'quote.accepted',
  'quote.rejected',
  'form.submitted',
];

/** The events a webhook subscribes to; none means every event. */
function webhookEvents(w: { events_json?: unknown }): string[] {
  try {
    const parsed: unknown = JSON.parse(String(w.events_json ?? '[]'));
    return Array.isArray(parsed) ? parsed.filter((e): e is string => typeof e === 'string' && e !== '*') : [];
  } catch {
    return [];
  }
}

const DELIVERY_BADGE = { delivered: 'success', failed: 'danger', pending: 'default' } as const;

export const WebhooksPage: React.FC = () => {
  const [log, setLog] = useState<{ webhook: Webhook; items: WebhookDelivery[] } | null>(null);

  return (
    <>
      <ScaffoldResource<Webhook>
        title="Webhooks"
        singular="Webhook"
        endpoint="/webhooks"
        listKey="webhooks"
        permPrefix="webhooks"
        columns={[
          { key: 'name', label: 'Name' },
          { key: 'url', label: 'URL' },
          {
            key: 'events_json',
            label: 'Events',
            render: (w) => {
              const events = webhookEvents(w);
              return events.length === 0 ? <Badge variant="primary">All events</Badge> : <span className="muted">{events.join(', ')}</span>;
            },
          },
          { key: 'is_active', label: 'Active', render: (w) => <Badge variant={w.is_active ? 'success' : 'default'}>{w.is_active ? 'Yes' : 'No'}</Badge> },
        ]}
        fields={[
          { name: 'name', label: 'Name', required: true },
          { name: 'url', label: 'Endpoint URL', required: true, placeholder: 'https://hooks.example.com/crm' },
          {
            name: 'events',
            label: 'Events',
            type: 'checkboxes',
            options: WEBHOOK_EVENTS.map((e) => ({ value: e, label: e })),
            help: 'Leave all unticked to receive every event.',
            fromRecord: webhookEvents,
          },
          { name: 'is_active', label: 'Active', type: 'checkbox', defaultValue: true },
        ]}
        transformPayload={({ events, ...rest }) => ({
          ...rest,
          events_json: JSON.stringify(Array.isArray(events) && events.length > 0 ? events : ['*']),
        })}
        rowActions={[
          {
            label: 'Ping',
            testId: 'webhook-ping',
            perm: 'webhooks.edit',
            onClick: async (w, _reload, setBanner) => {
              setBanner('');
              const { delivery } = await api.post<{ delivery: WebhookDelivery }>(`/webhooks/${w.id}/ping`);
              if (delivery.status !== 'delivered') throw new Error(`Ping failed: ${delivery.last_error}`);
              setBanner(`Ping delivered: the endpoint answered HTTP ${delivery.status_code}.`);
            },
          },
          {
            label: 'Deliveries',
            testId: 'webhook-deliveries',
            onClick: async (w) => {
              const res = await api.get<{ deliveries: WebhookDelivery[] }>(`/webhooks/${w.id}/deliveries`);
              setLog({ webhook: w, items: res.deliveries ?? [] });
            },
          },
          {
            label: 'Rotate Secret',
            testId: 'webhook-rotate',
            perm: 'webhooks.edit',
            onClick: async (w, _reload, setBanner) => {
              const res = await api.post<{ secret: string }>(`/webhooks/${w.id}/rotate-secret`);
              setBanner(`Secret rotated: ${res.secret}`);
            },
          },
        ]}
      />

      {log && (
        <Modal
          title={`Deliveries — ${log.webhook.name}`}
          ariaLabel="Webhook Deliveries"
          maxWidth={820}
          footer={<Button onClick={() => setLog(null)}>Close</Button>}
        >
          <DataTable<WebhookDelivery>
            columns={[
              { key: 'created_at', label: 'Queued', render: (d) => new Date(d.created_at).toLocaleString() },
              { key: 'event', label: 'Event' },
              { key: 'status', label: 'Status', render: (d) => <Badge variant={DELIVERY_BADGE[d.status] ?? 'default'}>{d.status}</Badge> },
              { key: 'status_code', label: 'HTTP', render: (d) => (d.status_code > 0 ? d.status_code : '—') },
              { key: 'attempts', label: 'Attempts' },
              { key: 'last_error', label: 'Last error', render: (d) => d.last_error || '—' },
            ]}
            rows={log.items}
            getRowKey={(d) => d.id}
            getRowTestId={(d) => `webhook-delivery-${d.id}`}
            emptyText="Nothing has been sent to this webhook yet."
          />
        </Modal>
      )}
    </>
  );
};

interface Setting {
  id: number;
  category: string;
  setting_key: string;
  value: string;
  default_value: string;
}

export const SettingsPage: React.FC = () => (
  <ScaffoldResource<Setting>
    title="Settings"
    singular="Setting"
    endpoint="/settings"
    listKey="settings"
    permPrefix="settings"
    columns={[
      { key: 'category', label: 'Category' },
      { key: 'setting_key', label: 'Key' },
      { key: 'value', label: 'Value' },
      { key: 'default_value', label: 'Default' },
    ]}
    fields={[
      { name: 'category', label: 'Category', defaultValue: 'general' },
      { name: 'setting_key', label: 'Setting Key', required: true },
      { name: 'value', label: 'Value' },
      { name: 'default_value', label: 'Default Value' },
    ]}
    rowActions={[
      {
        label: 'Reset',
        testId: 'setting-reset',
        perm: 'settings.edit',
        onClick: async (st, reload, setBanner) => {
          await api.post(`/settings/${st.id}/reset`);
          setBanner(`Setting "${st.setting_key}" reset to default.`);
          await reload();
        },
      },
    ]}
  />
);

interface Notification {
  id: number;
  title: string;
  body: string;
  is_read: boolean;
  created_at: string;
}

export const NotificationsPage: React.FC = () => (
  <ScaffoldResource<Notification>
    title="Notifications"
    singular="Notification"
    endpoint="/notifications"
    listKey="notifications"
    permPrefix="notifications"
    allowCreate={false}
    allowEdit={false}
    columns={[
      { key: 'title', label: 'Title' },
      { key: 'body', label: 'Message' },
      { key: 'is_read', label: 'Status', render: (n) => <Badge variant={n.is_read ? 'default' : 'primary'}>{n.is_read ? 'Read' : 'Unread'}</Badge> },
    ]}
    fields={[]}
    rowActions={[
      {
        label: 'Mark Read',
        testId: 'notif-read',
        visible: (n) => !n.is_read,
        onClick: async (n, reload, setBanner) => {
          await api.post(`/notifications/${n.id}/read`);
          setBanner('Notification marked as read.');
          await reload();
        },
      },
    ]}
  />
);

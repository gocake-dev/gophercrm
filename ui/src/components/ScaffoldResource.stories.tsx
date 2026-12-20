import React, { useEffect, useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { AuthContext, AuthContextValue, matchPermission } from '../auth/AuthContext';
import { ScaffoldResource } from './ScaffoldResource';
import { Badge } from './ui';

interface MockLead {
  id: number;
  first_name: string;
  last_name: string;
  email: string;
  company: string;
  status: string;
  source: string;
  notes: string;
}

const INITIAL_MOCK_LEADS: MockLead[] = [
  {
    id: 1,
    first_name: 'Ada',
    last_name: 'Lovelace',
    email: 'ada@analytical.example',
    company: 'Analytical Engines',
    status: 'qualified',
    source: 'web_form',
    notes: 'Interested in enterprise seats',
  },
  {
    id: 2,
    first_name: 'Grace',
    last_name: 'Hopper',
    email: 'grace@compiler.example',
    company: 'Compiler Works',
    status: 'converted',
    source: 'referral',
    notes: 'Converted Q1',
  },
  {
    id: 3,
    first_name: 'Alan',
    last_name: 'Turing',
    email: 'alan@bletchley.example',
    company: 'Enigma Labs',
    status: 'new',
    source: 'manual',
    notes: 'Follow up next week',
  },
];

function createMockAuth(permissions: Record<string, string>): AuthContextValue {
  return {
    user: { id: 1, email: 'admin@gophercrm.test', name: 'Storybook Admin', role: 'admin', is_active: true },
    permissions,
    loading: false,
    can: (permKey: string) => matchPermission(permissions, permKey),
    login: async () => {},
    register: async () => {},
    logout: async () => {},
    refreshMe: async () => {},
  };
}

const jsonResponse = (data: unknown, status = 200) =>
  new Response(JSON.stringify(data), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });

const MockLeadsBackend: React.FC<{
  initialLeads: MockLead[];
  permissions: Record<string, string>;
  children: React.ReactNode;
}> = ({ initialLeads, permissions, children }) => {
  const [ready, setReady] = useState(false);

  useEffect(() => {
    let store: MockLead[] = initialLeads.map((l) => ({ ...l }));
    let nextId = store.reduce((max, item) => Math.max(max, item.id), 0) + 1;
    const originalFetch = window.fetch.bind(window);

    window.fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
      const rawUrl = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (!rawUrl.startsWith('/api/v1/leads')) {
        return originalFetch(input, init);
      }

      const method = (init?.method ?? 'GET').toUpperCase();
      const url = new URL(rawUrl, window.location.origin);
      const path = url.pathname;

      if (method === 'GET' && path === '/api/v1/leads') {
        const search = (url.searchParams.get('search') ?? '').toLowerCase();
        const status = url.searchParams.get('status') ?? '';
        const filtered = store.filter((l) => {
          const matchesSearch =
            !search ||
            l.company.toLowerCase().includes(search) ||
            l.email.toLowerCase().includes(search) ||
            `${l.first_name} ${l.last_name}`.toLowerCase().includes(search);
          const matchesStatus = !status || l.status === status;
          return matchesSearch && matchesStatus;
        });
        return jsonResponse({
          leads: filtered,
          paging: { page: 1, limit: 20, count: filtered.length, pageCount: 1 },
        });
      }

      if (method === 'POST' && path === '/api/v1/leads') {
        const body = JSON.parse(String(init?.body ?? '{}')) as Partial<MockLead>;
        const created: MockLead = {
          id: nextId++,
          first_name: body.first_name ?? '',
          last_name: body.last_name ?? '',
          email: body.email ?? '',
          company: body.company ?? '',
          status: body.status ?? 'new',
          source: body.source ?? 'manual',
          notes: body.notes ?? '',
        };
        store = [created, ...store];
        return jsonResponse({ lead: created }, 201);
      }

      const convertMatch = path.match(/^\/api\/v1\/leads\/(\d+)\/convert$/);
      if (method === 'POST' && convertMatch) {
        const id = Number(convertMatch[1]);
        store = store.map((l) => (l.id === id ? { ...l, status: 'converted' } : l));
        return jsonResponse({ ok: true });
      }

      const idMatch = path.match(/^\/api\/v1\/leads\/(\d+)$/);
      if (idMatch) {
        const id = Number(idMatch[1]);
        if (method === 'PUT') {
          const body = JSON.parse(String(init?.body ?? '{}')) as Partial<MockLead>;
          store = store.map((l) => (l.id === id ? { ...l, ...body } : l));
          return jsonResponse({ ok: true });
        }
        if (method === 'DELETE') {
          store = store.filter((l) => l.id !== id);
          return new Response(null, { status: 204 });
        }
      }

      return jsonResponse({ error: 'Not found' }, 404);
    };

    setReady(true);
    return () => {
      window.fetch = originalFetch;
    };
  }, [initialLeads]);

  return (
    <AuthContext.Provider value={createMockAuth(permissions)}>
      {ready ? children : <div className="muted">Initializing mock API...</div>}
    </AuthContext.Provider>
  );
};

const LeadsScaffoldExample: React.FC = () => (
  <ScaffoldResource<MockLead>
    title="Leads"
    singular="Lead"
    endpoint="/leads"
    listKey="leads"
    permPrefix="leads"
    filters={[
      { param: 'search', label: 'Company', type: 'search' },
      {
        param: 'status',
        label: 'Status',
        type: 'select',
        options: ['new', 'contacted', 'qualified', 'converted', 'lost'].map((v) => ({ value: v, label: v })),
      },
    ]}
    columns={[
      { key: 'name', label: 'Name', render: (l) => `${l.first_name} ${l.last_name}`.trim() },
      { key: 'email', label: 'Email' },
      { key: 'company', label: 'Company' },
      {
        key: 'status',
        label: 'Status',
        render: (l) => <Badge variant={l.status === 'converted' ? 'success' : 'primary'}>{l.status}</Badge>,
      },
      { key: 'source', label: 'Source' },
    ]}
    fields={[
      { name: 'first_name', label: 'First Name', required: true },
      { name: 'last_name', label: 'Last Name' },
      { name: 'email', label: 'Email', type: 'email' },
      { name: 'company', label: 'Company' },
      {
        name: 'status',
        label: 'Status',
        type: 'select',
        defaultValue: 'new',
        options: ['new', 'contacted', 'qualified', 'lost'].map((v) => ({ value: v, label: v })),
      },
      { name: 'source', label: 'Source', defaultValue: 'manual' },
      { name: 'notes', label: 'Notes', type: 'textarea' },
    ]}
    rowActions={[
      {
        label: 'Convert',
        testId: 'convert-lead',
        perm: 'leads.convert',
        variant: 'primary',
        visible: (l) => l.status !== 'converted',
        onClick: async (l, reload, setBanner) => {
          await fetch(`/api/v1/leads/${l.id}/convert`, { method: 'POST' });
          setBanner(`Lead "${l.first_name}" converted to Customer.`);
          await reload();
        },
      },
    ]}
  />
);

const meta: Meta<typeof ScaffoldResource> = {
  title: 'App/ScaffoldResource',
  component: ScaffoldResource,
  tags: ['autodocs'],
};

export default meta;
type Story = StoryObj<typeof ScaffoldResource>;

export const LiveLeadsCRUD: Story = {
  render: () => (
    <MockLeadsBackend initialLeads={INITIAL_MOCK_LEADS} permissions={{ '*': 'all' }}>
      <LeadsScaffoldExample />
    </MockLeadsBackend>
  ),
};

export const ReadOnlyPermissions: Story = {
  render: () => (
    <MockLeadsBackend initialLeads={INITIAL_MOCK_LEADS} permissions={{ 'leads.index': 'all' }}>
      <LeadsScaffoldExample />
    </MockLeadsBackend>
  ),
};

export const EmptyResource: Story = {
  render: () => (
    <MockLeadsBackend initialLeads={[]} permissions={{ '*': 'all' }}>
      <LeadsScaffoldExample />
    </MockLeadsBackend>
  ),
};

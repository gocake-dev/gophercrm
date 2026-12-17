import React from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { AuthContext, AuthContextValue, matchPermission } from '../auth/AuthContext';
import { Layout } from './Layout';
import { Card, KPICard } from './ui';

function buildMockAuth(role: string, name: string, permissions: Record<string, string>): AuthContextValue {
  return {
    user: { id: 1, email: `${role}@gophercrm.test`, name, role, is_active: true },
    permissions,
    loading: false,
    can: (permKey: string) => matchPermission(permissions, permKey),
    login: async () => {},
    register: async () => {},
    logout: async () => {},
    refreshMe: async () => {},
  };
}

const SampleOutletContent: React.FC<{ title: string }> = ({ title }) => (
  <div>
    <h1>{title}</h1>
    <div className="grid grid-4" style={{ marginBottom: 16 }}>
      <KPICard label="Leads" value={42} />
      <KPICard label="Customers" value={18} />
      <KPICard label="Open Tickets" value={5} />
      <KPICard label="GEO Visibility" value="68%" />
    </div>
    <Card title="Active Workspace View">
      <div className="muted">
        Sidebar navigation automatically filters items based on the authenticated user&apos;s RBAC permissions.
      </div>
    </Card>
  </div>
);

const LayoutShowcase: React.FC<{
  role: string;
  name: string;
  permissions: Record<string, string>;
  initialPath?: string;
}> = ({ role, name, permissions, initialPath = '/' }) => (
  <AuthContext.Provider value={buildMockAuth(role, name, permissions)}>
    <MemoryRouter initialEntries={[initialPath]}>
      <Routes>
        <Route path="/" element={<Layout />}>
          <Route index element={<SampleOutletContent title="Dashboard" />} />
          <Route path="*" element={<SampleOutletContent title="CRM Section" />} />
        </Route>
      </Routes>
    </MemoryRouter>
  </AuthContext.Provider>
);

const meta: Meta<typeof Layout> = {
  title: 'App/Layout',
  component: Layout,
  tags: ['autodocs'],
  parameters: {
    layout: 'fullscreen',
  },
};

export default meta;
type Story = StoryObj<typeof Layout>;

export const AdminShell: Story = {
  render: () => (
    <LayoutShowcase
      role="admin"
      name="Ada Admin"
      permissions={{ '*': 'all' }}
      initialPath="/"
    />
  ),
};

export const SalesShell: Story = {
  render: () => (
    <LayoutShowcase
      role="sales"
      name="Sam Sales"
      permissions={{
        'dashboard.view': 'all',
        'notifications.index': 'own',
        'leads.*': 'all',
        'customers.*': 'all',
        'companies.*': 'all',
        'deals.*': 'all',
        'quotes.*': 'all',
        'tasks.*': 'own',
      }}
      initialPath="/leads"
    />
  ),
};

export const CustomerPortalShell: Story = {
  render: () => (
    <LayoutShowcase
      role="customer"
      name="Clara Customer"
      permissions={{
        'tickets.index': 'own',
        'tickets.view': 'own',
      }}
      initialPath="/tickets"
    />
  ),
};

import React from 'react';
import { NavLink, Outlet, useNavigate } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';
import { Badge, Button } from './ui';

interface NavItem {
  to: string;
  label: string;
  perm?: string;
}

const NAV_GROUPS: Array<{ title: string; items: NavItem[] }> = [
  {
    title: 'Overview',
    items: [
      { to: '/', label: 'Dashboard', perm: 'dashboard.view' },
      { to: '/notifications', label: 'Notifications', perm: 'notifications.index' },
    ],
  },
  {
    title: 'Sales',
    items: [
      { to: '/leads', label: 'Leads', perm: 'leads.index' },
      { to: '/customers', label: 'Customers', perm: 'customers.index' },
      { to: '/companies', label: 'Companies', perm: 'companies.index' },
      { to: '/deals', label: 'Deals', perm: 'deals.index' },
      { to: '/deals/pipeline', label: 'Pipeline Board', perm: 'deals.index' },
      { to: '/products', label: 'Products', perm: 'products.index' },
      { to: '/quotes', label: 'Quotes', perm: 'quotes.index' },
    ],
  },
  {
    title: 'Support & Work',
    items: [
      { to: '/tickets', label: 'Tickets', perm: 'tickets.index' },
      { to: '/tasks', label: 'Tasks', perm: 'tasks.index' },
      { to: '/labels', label: 'Labels', perm: 'labels.index' },
    ],
  },
  {
    title: 'GEO / AI Visibility',
    items: [
      { to: '/aeo', label: 'GEO Dashboard', perm: 'aeo.view' },
      { to: '/aeo/prompts', label: 'Tracked Prompts', perm: 'aeo_prompts.index' },
      { to: '/aeo/citations', label: 'Citations', perm: 'aeo.view' },
      { to: '/aeo/settings', label: 'GEO Settings', perm: 'aeo.view' },
    ],
  },
  {
    title: 'Automation & Admin',
    items: [
      { to: '/forms', label: 'Web Forms', perm: 'forms.index' },
      { to: '/automations', label: 'Automations', perm: 'automations.index' },
      { to: '/users', label: 'Users', perm: 'users.index' },
      { to: '/roles', label: 'Roles', perm: 'roles.index' },
      { to: '/audit-logs', label: 'Audit Logs', perm: 'audit.index' },
      { to: '/webhooks', label: 'Webhooks', perm: 'webhooks.index' },
      { to: '/settings', label: 'Settings', perm: 'settings.index' },
      { to: '/api-keys', label: 'API Keys', perm: 'apikeys.manage' },
    ],
  },
];

export const Layout: React.FC = () => {
  const { user, can, logout } = useAuth();
  const navigate = useNavigate();

  const onLogout = async () => {
    await logout();
    navigate('/login');
  };

  return (
    <div className="shell">
      <aside className="sidebar" aria-label="Main navigation">
        <div className="brand">GopherCRM 2.0</div>
        {NAV_GROUPS.map((group) => {
          const visible = group.items.filter((item) => !item.perm || can(item.perm));
          if (visible.length === 0) return null;
          return (
            <div key={group.title}>
              <div className="nav-group">{group.title}</div>
              {visible.map((item) => (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.to === '/' || item.to === '/deals' || item.to === '/aeo'}
                  className={({ isActive }) => `nav-link${isActive ? ' active' : ''}`}
                >
                  {item.label}
                </NavLink>
              ))}
            </div>
          );
        })}
      </aside>
      <div className="main">
        <header className="topbar">
          <div className="muted">Headless GoCake JSON CRM</div>
          <div className="row">
            <span data-testid="user-name">{user?.name}</span>
            <Badge variant="primary" data-testid="user-role">{user?.role}</Badge>
            <Button size="sm" onClick={onLogout} data-testid="logout-btn">
              Sign Out
            </Button>
          </div>
        </header>
        <main className="content">
          <Outlet />
        </main>
      </div>
    </div>
  );
};

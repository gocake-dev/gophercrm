import React, { useEffect, useState } from 'react';
import { api } from '../api/client';
import { Alert, Badge, Card, KPICard } from '../components/ui';

interface DashboardData {
  totals: {
    leads: number;
    customers: number;
    companies: number;
    open_tickets: number;
    pending_tasks: number;
  };
  lead_conversion_rate: number;
  leads_by_status: Record<string, number>;
  tickets_by_priority: Record<string, number>;
  tasks_by_status: Record<string, number>;
  won_by_currency: Record<string, number>;
}

export function formatMoney(minor: number, currency = 'USD'): string {
  return `${currency} ${(minor / 100).toFixed(2)}`;
}

export const DashboardPage: React.FC = () => {
  const [data, setData] = useState<DashboardData | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    api.get<DashboardData>('/dashboard')
      .then(setData)
      .catch((err) => setError(err instanceof Error ? err.message : 'Failed to load dashboard'));
  }, []);

  if (error) return <Alert variant="error">{error}</Alert>;
  if (!data) return <div className="muted">Loading dashboard...</div>;

  return (
    <div>
      <h1>Dashboard</h1>
      <div className="grid grid-4" style={{ marginBottom: 16 }}>
        <KPICard label="Leads" value={data.totals.leads} testId="kpi-leads" />
        <KPICard label="Customers" value={data.totals.customers} testId="kpi-customers" />
        <KPICard label="Companies" value={data.totals.companies} testId="kpi-companies" />
        <KPICard label="Conversion Rate" value={`${Math.round(data.lead_conversion_rate * 100)}%`} testId="kpi-conversion" />
        <KPICard label="Open Tickets" value={data.totals.open_tickets} testId="kpi-tickets" />
        <KPICard label="Pending Tasks" value={data.totals.pending_tasks} testId="kpi-tasks" />
      </div>

      <div className="grid grid-4">
        <Card title="Won Deals" titleAs="h3">
          {Object.keys(data.won_by_currency).length === 0 ? (
            <div className="muted">No won deals yet.</div>
          ) : (
            Object.entries(data.won_by_currency).map(([cur, minor]) => (
              <div key={cur} style={{ fontWeight: 600 }}>{formatMoney(minor, cur)}</div>
            ))
          )}
        </Card>
        <Card title="Leads by Status" titleAs="h3">
          {Object.keys(data.leads_by_status).length === 0 ? (
            <div className="muted">No leads yet.</div>
          ) : (
            Object.entries(data.leads_by_status).map(([k, v]) => (
              <div key={k} className="space-between"><span>{k}</span><Badge>{v}</Badge></div>
            ))
          )}
        </Card>
        <Card title="Tickets by Priority" titleAs="h3">
          {Object.keys(data.tickets_by_priority).length === 0 ? (
            <div className="muted">No tickets yet.</div>
          ) : (
            Object.entries(data.tickets_by_priority).map(([k, v]) => (
              <div key={k} className="space-between"><span>{k}</span><Badge>{v}</Badge></div>
            ))
          )}
        </Card>
        <Card title="Tasks by Status" titleAs="h3">
          {Object.keys(data.tasks_by_status).length === 0 ? (
            <div className="muted">No tasks yet.</div>
          ) : (
            Object.entries(data.tasks_by_status).map(([k, v]) => (
              <div key={k} className="space-between"><span>{k}</span><Badge>{v}</Badge></div>
            ))
          )}
        </Card>
      </div>
    </div>
  );
};

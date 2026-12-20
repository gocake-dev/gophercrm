import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api/client';
import { ScaffoldResource } from '../components/ScaffoldResource';
import { Alert, Badge, Button, Modal, PipelineCard, PipelineColumn } from '../components/ui';
import { formatMoney } from './DashboardPage';

interface Lead {
  id: number;
  first_name: string;
  last_name: string;
  email: string;
  phone: string;
  company: string;
  status: string;
  source: string;
  notes: string;
}

export const LeadsPage: React.FC = () => (
  <ScaffoldResource<Lead>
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
        options: ['new', 'contacted', 'qualified', 'unqualified', 'converted', 'lost'].map((v) => ({ value: v, label: v })),
      },
    ]}
    columns={[
      { key: 'name', label: 'Name', render: (l) => `${l.first_name} ${l.last_name}`.trim() },
      { key: 'email', label: 'Email' },
      { key: 'company', label: 'Company' },
      { key: 'status', label: 'Status', render: (l) => <Badge variant={l.status === 'converted' ? 'success' : 'primary'}>{l.status}</Badge> },
      { key: 'source', label: 'Source' },
    ]}
    fields={[
      { name: 'first_name', label: 'First Name', required: true },
      { name: 'last_name', label: 'Last Name' },
      { name: 'email', label: 'Email', type: 'email' },
      { name: 'phone', label: 'Phone' },
      { name: 'company', label: 'Company' },
      {
        name: 'status',
        label: 'Status',
        type: 'select',
        defaultValue: 'new',
        options: ['new', 'contacted', 'qualified', 'unqualified', 'lost'].map((v) => ({ value: v, label: v })),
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
          await api.post(`/leads/${l.id}/convert`);
          setBanner(`Lead "${l.first_name}" converted to Customer.`);
          await reload();
        },
      },
    ]}
  />
);

interface Customer {
  id: number;
  first_name: string;
  last_name: string;
  email: string;
  phone: string;
  company: string;
  website: string;
  city: string;
  country: string;
  notes: string;
}

export const CustomersPage: React.FC = () => (
  <ScaffoldResource<Customer>
    title="Customers"
    singular="Customer"
    endpoint="/customers"
    listKey="customers"
    permPrefix="customers"
    filters={[{ param: 'search', label: 'Company', type: 'search' }]}
    columns={[
      { key: 'name', label: 'Name', render: (c) => `${c.first_name} ${c.last_name}`.trim() },
      { key: 'email', label: 'Email' },
      { key: 'company', label: 'Company' },
      { key: 'website', label: 'Website' },
      { key: 'city', label: 'City' },
    ]}
    fields={[
      { name: 'first_name', label: 'First Name', required: true },
      { name: 'last_name', label: 'Last Name' },
      { name: 'email', label: 'Email', type: 'email', required: true },
      { name: 'phone', label: 'Phone' },
      { name: 'company', label: 'Company' },
      { name: 'website', label: 'Website' },
      { name: 'city', label: 'City' },
      { name: 'country', label: 'Country' },
      { name: 'notes', label: 'Notes', type: 'textarea' },
    ]}
  />
);

interface Company {
  id: number;
  name: string;
  domain?: string;
  industry: string;
  website: string;
  country: string;
  notes: string;
}

export const CompaniesPage: React.FC = () => (
  <ScaffoldResource<Company>
    title="Companies"
    singular="Company"
    endpoint="/companies"
    listKey="companies"
    permPrefix="companies"
    filters={[{ param: 'search', label: 'Name', type: 'search' }]}
    columns={[
      { key: 'name', label: 'Name' },
      { key: 'domain', label: 'Domain' },
      { key: 'industry', label: 'Industry' },
      { key: 'country', label: 'Country' },
    ]}
    fields={[
      { name: 'name', label: 'Name', required: true },
      { name: 'domain', label: 'Domain', placeholder: 'acme.com' },
      { name: 'industry', label: 'Industry' },
      { name: 'website', label: 'Website' },
      { name: 'country', label: 'Country' },
      { name: 'notes', label: 'Notes', type: 'textarea' },
    ]}
  />
);

interface Deal {
  id: number;
  title: string;
  stage: string;
  amount_minor: number;
  currency: string;
  probability: number;
  lost_reason: string;
  expected_close_date: string;
}

interface StageHistory {
  id: number;
  from_stage: string;
  to_stage: string;
  changed_at: string;
}

const DEAL_STAGES = ['qualification', 'proposal', 'negotiation', 'won', 'lost'];

export const DealsPage: React.FC = () => {
  const [historyModal, setHistoryModal] = useState<{ deal: Deal; items: StageHistory[] } | null>(null);

  return (
    <>
      <ScaffoldResource<Deal>
        title="Deals"
        singular="Deal"
        endpoint="/deals"
        listKey="deals"
        permPrefix="deals"
        headerExtra={<Link to="/deals/pipeline" className="btn">Pipeline Board</Link>}
        filters={[
          { param: 'search', label: 'Title', type: 'search' },
          { param: 'stage', label: 'Stage', type: 'select', options: DEAL_STAGES.map((v) => ({ value: v, label: v })) },
        ]}
        columns={[
          { key: 'title', label: 'Title' },
          { key: 'stage', label: 'Stage', render: (d) => <Badge variant={d.stage === 'won' ? 'success' : d.stage === 'lost' ? 'danger' : 'primary'}>{d.stage}</Badge> },
          { key: 'amount_minor', label: 'Amount', render: (d) => formatMoney(d.amount_minor, d.currency) },
          { key: 'probability', label: 'Probability', render: (d) => `${d.probability}%` },
        ]}
        fields={[
          { name: 'title', label: 'Title', required: true },
          { name: 'stage', label: 'Stage', type: 'select', defaultValue: 'qualification', options: DEAL_STAGES.map((v) => ({ value: v, label: v })) },
          { name: 'amount_minor', label: 'Amount (minor units, e.g. cents)', type: 'number', defaultValue: 0 },
          { name: 'currency', label: 'Currency', defaultValue: 'USD' },
          { name: 'expected_close_date', label: 'Expected Close Date', placeholder: '2026-12-31' },
          { name: 'lost_reason', label: 'Lost Reason' },
        ]}
        rowActions={[
          {
            label: 'History',
            testId: 'deal-history',
            onClick: async (d) => {
              const res = await api.get<{ history: StageHistory[] }>(`/deals/${d.id}/history`);
              setHistoryModal({ deal: d, items: res.history ?? [] });
            },
          },
        ]}
      />

      {historyModal && (
        <Modal
          title={`Stage History — ${historyModal.deal.title}`}
          ariaLabel="Deal Stage History"
          footer={<Button onClick={() => setHistoryModal(null)}>Close</Button>}
        >
          {historyModal.items.map((h) => (
            <div key={h.id} className="space-between" style={{ padding: '6px 0', borderBottom: '1px solid var(--border)' }}>
              <span>{h.from_stage || '(created)'} &rarr; <strong>{h.to_stage}</strong></span>
              <span className="muted">{h.changed_at}</span>
            </div>
          ))}
        </Modal>
      )}
    </>
  );
};

interface PipelineBucket {
  stage: string;
  count: number;
  totals: Record<string, number>;
  deals: Deal[];
}

export const PipelineBoardPage: React.FC = () => {
  const [stages, setStages] = useState<PipelineBucket[]>([]);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    try {
      const res = await api.get<{ stages: PipelineBucket[] }>('/deals/pipeline');
      setStages(res.stages ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load pipeline');
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const moveStage = async (dealId: number, stage: string) => {
    await api.put(`/deals/${dealId}`, { stage });
    await load();
  };

  return (
    <div>
      <div className="space-between" style={{ marginBottom: 16 }}>
        <h1>Deal Pipeline Board</h1>
        <Link to="/deals" className="btn">List View</Link>
      </div>
      {error && <Alert variant="error">{error}</Alert>}
      <div className="grid grid-5">
        {stages.map((col) => (
          <PipelineColumn
            key={col.stage}
            stage={col.stage}
            count={col.count}
            summary={Object.entries(col.totals).map(([cur, minor]) => formatMoney(minor, cur)).join(' · ') || 'No value'}
          >
            {col.deals.map((d) => (
              <PipelineCard
                key={d.id}
                title={d.title}
                subtitle={`${formatMoney(d.amount_minor, d.currency)} (${d.probability}%)`}
                stage={d.stage}
                stages={DEAL_STAGES}
                testId={`pipeline-deal-${d.id}`}
                onStageChange={(next) => void moveStage(d.id, next)}
              />
            ))}
          </PipelineColumn>
        ))}
      </div>
    </div>
  );
};

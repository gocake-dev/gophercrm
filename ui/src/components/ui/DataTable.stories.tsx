import React, { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { Badge } from './Badge';
import { Button } from './Button';
import { Card } from './Card';
import { DataTable, DataTableColumn } from './DataTable';

interface SampleLead {
  id: number;
  name: string;
  email: string;
  company: string;
  status: 'new' | 'qualified' | 'converted';
}

const SAMPLE_LEADS: SampleLead[] = [
  { id: 1, name: 'Ada Lovelace', email: 'ada@analytical.example', company: 'Analytical Engines', status: 'qualified' },
  { id: 2, name: 'Grace Hopper', email: 'grace@cobol.example', company: 'Compiler Works', status: 'converted' },
  { id: 3, name: 'Alan Turing', email: 'alan@bletchley.example', company: 'Enigma Labs', status: 'new' },
];

const COLUMNS: DataTableColumn<SampleLead>[] = [
  { key: 'name', label: 'Name' },
  { key: 'email', label: 'Email' },
  { key: 'company', label: 'Company' },
  {
    key: 'status',
    label: 'Status',
    render: (lead) => (
      <Badge variant={lead.status === 'converted' ? 'success' : 'primary'}>{lead.status}</Badge>
    ),
  },
];

const meta: Meta<typeof DataTable> = {
  title: 'UI/DataTable',
  component: DataTable,
  tags: ['autodocs'],
};

export default meta;
type Story = StoryObj<typeof DataTable>;

export const WithActions: Story = {
  render: () => (
    <Card>
      <DataTable<SampleLead>
        columns={COLUMNS}
        rows={SAMPLE_LEADS}
        getRowKey={(r) => r.id}
        renderActions={(r) => (
          <div className="row">
            {r.status !== 'converted' && <Button size="sm" variant="primary">Convert</Button>}
            <Button size="sm">Edit</Button>
            <Button size="sm" variant="danger">Delete</Button>
          </div>
        )}
      />
    </Card>
  ),
};

const PaginatedTableDemo: React.FC = () => {
  const [page, setPage] = useState(1);
  const allRows: SampleLead[] = Array.from({ length: 7 }, (_, i) => ({
    id: i + 1,
    name: `Lead Contact #${i + 1}`,
    email: `contact${i + 1}@example.com`,
    company: `Company ${i + 1}`,
    status: i % 3 === 0 ? 'converted' : i % 2 === 0 ? 'qualified' : 'new',
  }));
  const limit = 3;
  const slice = allRows.slice((page - 1) * limit, page * limit);

  return (
    <Card>
      <DataTable<SampleLead>
        columns={COLUMNS}
        rows={slice}
        getRowKey={(r) => r.id}
        page={page}
        paging={{ page, limit, count: allRows.length, pageCount: Math.ceil(allRows.length / limit) }}
        onPageChange={setPage}
      />
    </Card>
  );
};

export const WithPagination: Story = {
  render: () => <PaginatedTableDemo />,
};

export const LoadingState: Story = {
  render: () => (
    <Card>
      <DataTable<SampleLead>
        columns={COLUMNS}
        rows={[]}
        getRowKey={(r) => r.id}
        loading
        loadingText="Loading leads..."
      />
    </Card>
  ),
};

export const EmptyState: Story = {
  render: () => (
    <Card>
      <DataTable<SampleLead>
        columns={COLUMNS}
        rows={[]}
        getRowKey={(r) => r.id}
        emptyText="No leads found."
        emptyTestId="empty-state"
      />
    </Card>
  ),
};

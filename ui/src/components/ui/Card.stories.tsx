import type { Meta, StoryObj } from '@storybook/react-vite';
import { Badge } from './Badge';
import { Button } from './Button';
import { Card, KPICard } from './Card';

const meta: Meta<typeof Card> = {
  title: 'UI/Card',
  component: Card,
  tags: ['autodocs'],
};

export default meta;
type Story = StoryObj<typeof Card>;

export const BasicCard: Story = {
  render: () => (
    <Card title="Leads by Status" titleAs="h3" style={{ maxWidth: 340 }}>
      <div className="space-between"><span>new</span><Badge>12</Badge></div>
      <div className="space-between"><span>qualified</span><Badge>7</Badge></div>
      <div className="space-between"><span>converted</span><Badge variant="success">4</Badge></div>
    </Card>
  ),
};

export const CardWithHeaderAction: Story = {
  render: () => (
    <Card
      title="Brand Profile"
      headerExtra={<Button size="sm" variant="primary">Run Check</Button>}
      style={{ maxWidth: 480 }}
    >
      <p className="muted" style={{ margin: 0 }}>
        Configure owned domains, aliases, and competitors for GEO answer-engine tracking.
      </p>
    </Card>
  ),
};

export const KPIGrid: Story = {
  render: () => (
    <div className="grid grid-4">
      <KPICard label="Leads" value={48} testId="kpi-leads" />
      <KPICard label="Customers" value={19} testId="kpi-customers" />
      <KPICard label="Conversion Rate" value="39%" testId="kpi-conversion" />
      <KPICard label="Tracked Brand" value="Halvenmark Studio" compactValue testId="aeo-brand-kpi" />
    </div>
  ),
};

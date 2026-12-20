import type { Meta, StoryObj } from '@storybook/react-vite';
import { Badge } from './Badge';

const meta: Meta<typeof Badge> = {
  title: 'UI/Badge',
  component: Badge,
  tags: ['autodocs'],
  argTypes: {
    variant: {
      control: 'select',
      options: ['default', 'primary', 'success', 'warning', 'danger'],
    },
    color: { control: 'color' },
  },
  args: {
    children: 'qualified',
    variant: 'primary',
  },
};

export default meta;
type Story = StoryObj<typeof Badge>;

export const Default: Story = {
  args: { children: 'draft', variant: 'default' },
};

export const Primary: Story = {
  args: { children: 'admin', variant: 'primary' },
};

export const Success: Story = {
  args: { children: 'converted', variant: 'success' },
};

export const Warning: Story = {
  args: { children: 'Internal', variant: 'warning' },
};

export const Danger: Story = {
  args: { children: 'urgent', variant: 'danger' },
};

export const CustomLabelColor: Story = {
  args: { children: 'VIP Account', color: '#dc2626' },
};

export const AllVariants: Story = {
  render: () => (
    <div className="row">
      <Badge variant="default">Default</Badge>
      <Badge variant="primary">Primary</Badge>
      <Badge variant="success">Success</Badge>
      <Badge variant="warning">Warning</Badge>
      <Badge variant="danger">Danger</Badge>
      <Badge color="#3b82f6">Enterprise</Badge>
      <Badge color="#7c3aed">GEO Priority</Badge>
      <Badge color="#dc2626">Escalation</Badge>
    </div>
  ),
};

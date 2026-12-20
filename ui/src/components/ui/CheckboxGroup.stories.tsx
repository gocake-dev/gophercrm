import { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { CheckboxGroup } from './CheckboxGroup';

const meta: Meta<typeof CheckboxGroup> = {
  title: 'UI/CheckboxGroup',
  component: CheckboxGroup,
  tags: ['autodocs'],
};

export default meta;
type Story = StoryObj<typeof CheckboxGroup>;

const events = ['lead.created', 'lead.converted', 'deal.stage_changed', 'ticket.created', 'quote.accepted'].map((v) => ({
  value: v,
  label: v,
}));

export const WebhookEvents: Story = {
  render: () => {
    const [values, setValues] = useState<string[]>(['lead.created', 'quote.accepted']);
    return (
      <CheckboxGroup
        id="events"
        label="Events"
        options={events}
        values={values}
        onChange={setValues}
        help="Leave all unticked to receive every event."
      />
    );
  },
};

export const NothingTicked: Story = {
  args: { id: 'none', label: 'Events', options: events, values: [] },
};

export const Disabled: Story = {
  args: { id: 'disabled', label: 'Events', options: events, values: ['ticket.created'], disabled: true },
};

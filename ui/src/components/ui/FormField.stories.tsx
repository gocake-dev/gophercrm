import React, { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { Button } from './Button';
import { Card } from './Card';
import { FormField } from './FormField';

const meta: Meta<typeof FormField> = {
  title: 'UI/FormField',
  component: FormField,
  tags: ['autodocs'],
  decorators: [
    (Story) => (
      <div style={{ maxWidth: 420 }}>
        <Story />
      </div>
    ),
  ],
};

export default meta;
type Story = StoryObj<typeof FormField>;

export const TextInput: Story = {
  args: {
    id: 'ff-company',
    label: 'Company Name',
    type: 'text',
    value: 'Halvenmark Studio',
    placeholder: 'Acme Corp',
    required: true,
  },
};

export const PasswordWithToggle: Story = {
  render: () => {
    const [pw, setPw] = useState('SuperSecret!42');
    return (
      <FormField
        id="ff-password"
        label="Password"
        type="password"
        value={pw}
        onChange={setPw}
        showPasswordToggle
        required
      />
    );
  },
};

export const SelectInput: Story = {
  render: () => {
    const [stage, setStage] = useState('proposal');
    return (
      <FormField
        id="ff-stage"
        label="Deal Stage"
        type="select"
        value={stage}
        onChange={setStage}
        options={[
          { value: 'qualification', label: 'Qualification' },
          { value: 'proposal', label: 'Proposal' },
          { value: 'negotiation', label: 'Negotiation' },
          { value: 'won', label: 'Won' },
        ]}
      />
    );
  },
};

export const TextareaInput: Story = {
  render: () => {
    const [notes, setNotes] = useState('Interested in annual enterprise seats + GEO module.');
    return (
      <FormField
        id="ff-notes"
        label="Notes"
        type="textarea"
        rows={3}
        value={notes}
        onChange={setNotes}
      />
    );
  },
};

export const InlineCheckbox: Story = {
  render: () => {
    const [checked, setChecked] = useState(true);
    return (
      <FormField
        id="ff-remember"
        label="Remember me on this device"
        type="checkbox"
        inlineCheckbox
        checked={checked}
        onCheckedChange={setChecked}
      />
    );
  },
};

const CompleteFormDemo: React.FC = () => {
  const [email, setEmail] = useState('ada@analytical.example');
  const [amount, setAmount] = useState('250000');
  const [status, setStatus] = useState('qualified');
  const [notes, setNotes] = useState('');
  const [active, setActive] = useState(true);

  return (
    <Card title="New Lead">
      <form onSubmit={(e) => e.preventDefault()}>
        <FormField id="demo-email" label="Email" type="email" value={email} onChange={setEmail} required />
        <FormField id="demo-amount" label="Budget (minor units)" type="number" value={amount} onChange={setAmount} />
        <FormField
          id="demo-status"
          label="Status"
          type="select"
          value={status}
          onChange={setStatus}
          options={[
            { value: 'new', label: 'new' },
            { value: 'contacted', label: 'contacted' },
            { value: 'qualified', label: 'qualified' },
          ]}
        />
        <FormField id="demo-notes" label="Notes" type="textarea" value={notes} onChange={setNotes} placeholder="Context..." />
        <FormField id="demo-active" label="Active lead" type="checkbox" inlineCheckbox checked={active} onCheckedChange={setActive} />
        <Button type="submit" variant="primary" fullWidth>Save Lead</Button>
      </form>
    </Card>
  );
};

export const CompleteForm: Story = {
  render: () => <CompleteFormDemo />,
};

export const WithHelp: Story = {
  args: {
    id: 'ff-help',
    label: 'Allowed origins',
    value: 'https://example.com',
    help: 'Comma-separated. Leave empty to accept submissions from any site.',
  },
};

export const WithError: Story = {
  args: {
    id: 'ff-error',
    label: 'Email',
    type: 'email',
    value: 'not-an-email',
    error: 'Enter a valid email address',
  },
};

import React, { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { Badge } from './Badge';
import { Button } from './Button';
import { FormField } from './FormField';
import { Modal } from './Modal';

const meta: Meta<typeof Modal> = {
  title: 'UI/Modal',
  component: Modal,
  tags: ['autodocs'],
  parameters: {
    layout: 'fullscreen',
  },
};

export default meta;
type Story = StoryObj<typeof Modal>;

const InteractiveModalDemo: React.FC = () => {
  const [open, setOpen] = useState(true);
  const [name, setName] = useState('Ada Lovelace');
  const [status, setStatus] = useState('qualified');

  return (
    <div style={{ padding: 24, minHeight: 420 }}>
      <Button variant="primary" onClick={() => setOpen(true)}>Open Modal</Button>
      <Modal
        open={open}
        title="Edit Lead"
        ariaLabel="Edit Lead"
        footer={(
          <>
            <Button onClick={() => setOpen(false)}>Cancel</Button>
            <Button variant="primary" onClick={() => setOpen(false)}>Save Changes</Button>
          </>
        )}
      >
        <FormField id="story-lead-name" label="Name" value={name} onChange={setName} required />
        <FormField
          id="story-lead-status"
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
      </Modal>
    </div>
  );
};

export const InteractiveDialog: Story = {
  render: () => <InteractiveModalDemo />,
};

export const WideWithHeaderExtra: Story = {
  render: () => (
    <div style={{ padding: 24, minHeight: 420 }}>
      <Modal
        title="Form Fields — Contact Us"
        ariaLabel="Edit Form Fields"
        maxWidth={720}
        headerExtra={<Button size="sm">+ Add Field</Button>}
        footer={(
          <>
            <Button>Cancel</Button>
            <Button variant="primary">Save Fields</Button>
          </>
        )}
      >
        <div className="space-between" style={{ padding: '8px 0', borderBottom: '1px solid var(--border)' }}>
          <span><strong>First Name</strong> <span className="muted">(first_name)</span></span>
          <Badge variant="primary">text</Badge>
        </div>
        <div className="space-between" style={{ padding: '8px 0', borderBottom: '1px solid var(--border)' }}>
          <span><strong>Email</strong> <span className="muted">(email)</span></span>
          <Badge variant="primary">email</Badge>
        </div>
        <div className="space-between" style={{ padding: '8px 0' }}>
          <span><strong>Message</strong> <span className="muted">(notes)</span></span>
          <Badge>textarea</Badge>
        </div>
      </Modal>
    </div>
  ),
};

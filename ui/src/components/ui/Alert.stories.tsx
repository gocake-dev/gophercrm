import type { Meta, StoryObj } from '@storybook/react-vite';
import { Alert } from './Alert';

const meta: Meta<typeof Alert> = {
  title: 'UI/Alert',
  component: Alert,
  tags: ['autodocs'],
  argTypes: {
    variant: {
      control: 'select',
      options: ['error', 'success'],
    },
  },
};

export default meta;
type Story = StoryObj<typeof Alert>;

export const ErrorAlert: Story = {
  args: {
    variant: 'error',
    children: 'domain: company with this normalized domain already exists',
  },
};

export const SuccessAlert: Story = {
  args: {
    variant: 'success',
    children: 'Lead "Ada" converted to Customer.',
  },
};

export const ApiKeyCreated: Story = {
  render: () => (
    <Alert variant="success">
      New API key (shown once): <code>gcrm_live_9f8e7d6c5b4a3210</code>
    </Alert>
  ),
};

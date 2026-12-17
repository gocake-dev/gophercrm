import React, { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { PipelineCard, PipelineColumn } from './Pipeline';

const STAGES = ['qualification', 'proposal', 'negotiation', 'won', 'lost'];

interface MockDeal {
  id: number;
  title: string;
  stage: string;
  amount: string;
  probability: number;
}

const INITIAL_DEALS: MockDeal[] = [
  { id: 1, title: 'Halvenmark Retainer', stage: 'qualification', amount: 'EUR 12000.00', probability: 20 },
  { id: 2, title: 'Larkhollow Migration', stage: 'proposal', amount: 'USD 28500.00', probability: 50 },
  { id: 3, title: 'Northbeam Annual Seats', stage: 'negotiation', amount: 'USD 45000.00', probability: 75 },
  { id: 4, title: 'Cartforge GEO Suite', stage: 'won', amount: 'EUR 19000.00', probability: 100 },
];

const meta: Meta<typeof PipelineColumn> = {
  title: 'UI/Pipeline',
  component: PipelineColumn,
  tags: ['autodocs'],
};

export default meta;
type Story = StoryObj<typeof PipelineColumn>;

const InteractivePipelineDemo: React.FC = () => {
  const [deals, setDeals] = useState<MockDeal[]>(INITIAL_DEALS);

  const move = (id: number, nextStage: string) => {
    setDeals((prev) => prev.map((d) => (d.id === id ? { ...d, stage: nextStage } : d)));
  };

  return (
    <div className="grid grid-5">
      {STAGES.map((stage) => {
        const inStage = deals.filter((d) => d.stage === stage);
        return (
          <PipelineColumn
            key={stage}
            stage={stage}
            count={inStage.length}
            summary={inStage.length > 0 ? `${inStage.length} deal(s)` : 'No value'}
          >
            {inStage.map((d) => (
              <PipelineCard
                key={d.id}
                title={d.title}
                subtitle={`${d.amount} (${d.probability}%)`}
                stage={d.stage}
                stages={STAGES}
                onStageChange={(next) => move(d.id, next)}
              />
            ))}
          </PipelineColumn>
        );
      })}
    </div>
  );
};

export const InteractiveBoard: Story = {
  render: () => <InteractivePipelineDemo />,
};

export const SingleColumn: Story = {
  render: () => (
    <div style={{ maxWidth: 260 }}>
      <PipelineColumn stage="proposal" count={2} summary="USD 73500.00">
        <PipelineCard
          title="Larkhollow Migration"
          subtitle="USD 28500.00 (50%)"
          stage="proposal"
          stages={STAGES}
          onStageChange={() => {}}
        />
        <PipelineCard
          title="Northbeam Annual Seats"
          subtitle="USD 45000.00 (75%)"
          stage="proposal"
          stages={STAGES}
          onStageChange={() => {}}
        />
      </PipelineColumn>
    </div>
  ),
};

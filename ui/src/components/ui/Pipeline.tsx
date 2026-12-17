import React from 'react';
import { Badge } from './Badge';

export interface PipelineCardProps {
  title: string;
  subtitle?: React.ReactNode;
  stage: string;
  stages: string[];
  onStageChange: (nextStage: string) => void;
  testId?: string;
  selectAriaLabel?: string;
}

export const PipelineCard: React.FC<PipelineCardProps> = ({
  title,
  subtitle,
  stage,
  stages,
  onStageChange,
  testId,
  selectAriaLabel,
}) => (
  <div className="pipeline-card" data-testid={testId}>
    <div style={{ fontWeight: 600 }}>{title}</div>
    {subtitle && (
      <div className="muted" style={{ marginBottom: 8 }}>
        {subtitle}
      </div>
    )}
    <select
      aria-label={selectAriaLabel ?? `Move ${title} stage`}
      value={stage}
      onChange={(e) => onStageChange(e.target.value)}
    >
      {stages.map((s) => (
        <option key={s} value={s}>
          {s}
        </option>
      ))}
    </select>
  </div>
);

export interface PipelineColumnProps {
  stage: string;
  count: number;
  summary?: React.ReactNode;
  testId?: string;
  children?: React.ReactNode;
}

export const PipelineColumn: React.FC<PipelineColumnProps> = ({
  stage,
  count,
  summary = 'No value',
  testId,
  children,
}) => (
  <div className="pipeline-col" data-testid={testId ?? `pipeline-col-${stage}`}>
    <div className="space-between" style={{ marginBottom: 8 }}>
      <strong style={{ textTransform: 'capitalize' }}>{stage}</strong>
      <Badge>{count}</Badge>
    </div>
    <div className="muted" style={{ marginBottom: 10 }}>
      {summary}
    </div>
    {children}
  </div>
);

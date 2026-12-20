import React from 'react';

export interface CardProps extends Omit<React.HTMLAttributes<HTMLDivElement>, 'title'> {
  title?: React.ReactNode;
  titleAs?: 'h2' | 'h3';
  headerExtra?: React.ReactNode;
}

export const Card: React.FC<CardProps> = ({
  title,
  titleAs = 'h2',
  headerExtra,
  className = '',
  children,
  ...rest
}) => {
  const classes = ['card', className].filter(Boolean).join(' ');
  const Heading = titleAs;

  return (
    <div className={classes} {...rest}>
      {title && (
        headerExtra ? (
          <div className="space-between" style={{ marginBottom: 10 }}>
            <Heading style={{ margin: 0 }}>{title}</Heading>
            {headerExtra}
          </div>
        ) : (
          <Heading>{title}</Heading>
        )
      )}
      {children}
    </div>
  );
};

export interface KPICardProps {
  label: string;
  value: React.ReactNode;
  compactValue?: boolean;
  testId?: string;
  className?: string;
}

export const KPICard: React.FC<KPICardProps> = ({
  label,
  value,
  compactValue = false,
  testId,
  className = '',
}) => (
  <Card className={className} data-testid={testId}>
    <div className="muted">{label}</div>
    {compactValue ? (
      <div style={{ fontSize: 18, fontWeight: 700, marginTop: 6 }}>{value}</div>
    ) : (
      <div className="kpi-val">{value}</div>
    )}
  </Card>
);

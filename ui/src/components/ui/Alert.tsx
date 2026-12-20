import React from 'react';

export type AlertVariant = 'error' | 'success';

export interface AlertProps extends React.HTMLAttributes<HTMLDivElement> {
  variant?: AlertVariant;
}

export const Alert: React.FC<AlertProps> = ({
  variant = 'error',
  role,
  className = '',
  children,
  ...rest
}) => {
  const resolvedRole = role ?? (variant === 'success' ? 'status' : 'alert');
  const classes = ['alert', `alert-${variant}`, className].filter(Boolean).join(' ');

  return (
    <div className={classes} role={resolvedRole} {...rest}>
      {children}
    </div>
  );
};

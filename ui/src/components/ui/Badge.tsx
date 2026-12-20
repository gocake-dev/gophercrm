import React from 'react';

export type BadgeVariant = 'default' | 'primary' | 'success' | 'warning' | 'danger';

export interface BadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
  variant?: BadgeVariant;
  /** Optional custom background color (e.g. hex color for task labels). Renders white text. */
  color?: string;
}

export const Badge: React.FC<BadgeProps> = ({
  variant = 'default',
  color,
  className = '',
  style,
  children,
  ...rest
}) => {
  const classes = [
    'badge',
    !color && variant !== 'default' ? `badge-${variant}` : '',
    className,
  ]
    .filter(Boolean)
    .join(' ');

  const mergedStyle = color ? { background: color, color: '#fff', ...style } : style;

  return (
    <span className={classes} style={mergedStyle} {...rest}>
      {children}
    </span>
  );
};

import React from 'react';

export type ButtonVariant = 'default' | 'primary' | 'danger';
export type ButtonSize = 'md' | 'sm';

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  fullWidth?: boolean;
}

export const Button: React.FC<ButtonProps> = ({
  variant = 'default',
  size = 'md',
  fullWidth = false,
  type = 'button',
  className = '',
  style,
  children,
  ...rest
}) => {
  const classes = [
    'btn',
    variant === 'primary' ? 'btn-primary' : variant === 'danger' ? 'btn-danger' : '',
    size === 'sm' ? 'btn-sm' : '',
    className,
  ]
    .filter(Boolean)
    .join(' ');

  const mergedStyle = fullWidth ? { width: '100%', ...style } : style;

  return (
    <button type={type} className={classes} style={mergedStyle} {...rest}>
      {children}
    </button>
  );
};

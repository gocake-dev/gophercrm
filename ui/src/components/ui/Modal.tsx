import React from 'react';

export interface ModalProps {
  open?: boolean;
  title: React.ReactNode;
  ariaLabel: string;
  headerExtra?: React.ReactNode;
  footer?: React.ReactNode;
  maxWidth?: number | string;
  children: React.ReactNode;
}

export const Modal: React.FC<ModalProps> = ({
  open = true,
  title,
  ariaLabel,
  headerExtra,
  footer,
  maxWidth,
  children,
}) => {
  if (!open) return null;

  return (
    <div className="modal-backdrop" role="dialog" aria-modal="true" aria-label={ariaLabel}>
      <div className="modal" style={maxWidth ? { maxWidth } : undefined}>
        {headerExtra ? (
          <div className="space-between" style={{ marginBottom: 12 }}>
            <h2>{title}</h2>
            {headerExtra}
          </div>
        ) : (
          <h2>{title}</h2>
        )}
        {children}
        {footer && (
          <div className="row" style={{ justifyContent: 'flex-end', marginTop: 14 }}>
            {footer}
          </div>
        )}
      </div>
    </div>
  );
};

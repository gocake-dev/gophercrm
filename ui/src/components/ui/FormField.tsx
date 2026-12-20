import React, { useState } from 'react';
import { Button } from './Button';

export type FormFieldType =
  | 'text'
  | 'email'
  | 'tel'
  | 'number'
  | 'password'
  | 'select'
  | 'textarea'
  | 'checkbox';

export interface SelectOption {
  value: string;
  label: string;
}

export interface FormFieldProps {
  id: string;
  label: React.ReactNode;
  type?: FormFieldType;
  value?: string | number;
  checked?: boolean;
  onChange?: (value: string) => void;
  onCheckedChange?: (checked: boolean) => void;
  options?: SelectOption[];
  placeholderOption?: string;
  required?: boolean;
  placeholder?: string;
  rows?: number;
  step?: string | number;
  disabled?: boolean;
  /** A short explanation shown under the input. */
  help?: React.ReactNode;
  /** A validation message shown under the input; marks the field invalid. */
  error?: React.ReactNode;
  /** Render checkbox and label side-by-side in a row (e.g. "Remember me"). */
  inlineCheckbox?: boolean;
  /** For type="password", renders an inline Show/Hide toggle button. */
  showPasswordToggle?: boolean;
  className?: string;
  style?: React.CSSProperties;
}

export const FormField: React.FC<FormFieldProps> = ({
  id,
  label,
  type = 'text',
  value = '',
  checked = false,
  onChange,
  onCheckedChange,
  options = [],
  placeholderOption,
  required,
  placeholder,
  rows = 3,
  step,
  disabled,
  help,
  error,
  inlineCheckbox = false,
  showPasswordToggle = false,
  className = '',
  style,
}) => {
  const [showPw, setShowPw] = useState(false);
  const notes = (
    <>
      {help && <div className="muted field-help">{help}</div>}
      {error && (
        <div className="field-error" role="alert" id={`${id}-error`}>
          {error}
        </div>
      )}
    </>
  );

  if (type === 'checkbox' && inlineCheckbox) {
    return (
      <div className={['field', 'row', className].filter(Boolean).join(' ')} style={style}>
        <input
          id={id}
          type="checkbox"
          required={required}
          disabled={disabled}
          checked={checked}
          onChange={(e) => onCheckedChange?.(e.target.checked)}
        />
        <label htmlFor={id} style={{ marginBottom: 0 }}>
          {label}
        </label>
        {notes}
      </div>
    );
  }

  return (
    <div className={['field', className].filter(Boolean).join(' ')} style={style}>
      <label htmlFor={id}>{label}</label>
      {type === 'textarea' ? (
        <textarea
          id={id}
          rows={rows}
          required={required}
          disabled={disabled}
          placeholder={placeholder}
          value={String(value)}
          onChange={(e) => onChange?.(e.target.value)}
        />
      ) : type === 'select' ? (
        <select
          id={id}
          required={required}
          disabled={disabled}
          value={String(value)}
          onChange={(e) => onChange?.(e.target.value)}
        >
          {placeholderOption !== undefined && <option value="">{placeholderOption}</option>}
          {options.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      ) : type === 'checkbox' ? (
        <input
          id={id}
          type="checkbox"
          required={required}
          disabled={disabled}
          checked={checked}
          onChange={(e) => onCheckedChange?.(e.target.checked)}
        />
      ) : type === 'password' && showPasswordToggle ? (
        <div className="row" style={{ flexWrap: 'nowrap' }}>
          <input
            id={id}
            type={showPw ? 'text' : 'password'}
            required={required}
            disabled={disabled}
            placeholder={placeholder}
            value={String(value)}
            onChange={(e) => onChange?.(e.target.value)}
          />
          <Button
            size="sm"
            onClick={() => setShowPw((v) => !v)}
            aria-label="Toggle password visibility"
          >
            {showPw ? 'Hide' : 'Show'}
          </Button>
        </div>
      ) : (
        <input
          id={id}
          type={type}
          step={step}
          required={required}
          disabled={disabled}
          placeholder={placeholder}
          value={String(value)}
          onChange={(e) => onChange?.(e.target.value)}
        />
      )}
      {notes}
    </div>
  );
};

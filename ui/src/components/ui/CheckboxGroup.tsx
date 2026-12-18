import React from 'react';
import { SelectOption } from './FormField';

export interface CheckboxGroupProps {
  id: string;
  label: React.ReactNode;
  options: SelectOption[];
  /** The values of the ticked options. */
  values: string[];
  onChange: (values: string[]) => void;
  help?: React.ReactNode;
  disabled?: boolean;
}

/** A labelled set of checkboxes for choosing any number of options. */
export const CheckboxGroup: React.FC<CheckboxGroupProps> = ({ id, label, options, values, onChange, help, disabled }) => {
  const toggle = (value: string, ticked: boolean) => {
    const next = options.map((o) => o.value).filter((v) => (v === value ? ticked : values.includes(v)));
    onChange(next);
  };

  return (
    <fieldset className="field checkbox-group" id={id} disabled={disabled}>
      <legend>{label}</legend>
      <div className="checkbox-group-options">
        {options.map((o) => (
          <label key={o.value} className="row" htmlFor={`${id}-${o.value}`}>
            <input
              id={`${id}-${o.value}`}
              type="checkbox"
              checked={values.includes(o.value)}
              onChange={(e) => toggle(o.value, e.target.checked)}
            />
            {o.label}
          </label>
        ))}
      </div>
      {help && <div className="muted field-help">{help}</div>}
    </fieldset>
  );
};

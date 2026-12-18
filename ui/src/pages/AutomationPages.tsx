import React, { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api, APIError } from '../api/client';
import { ScaffoldResource } from '../components/ScaffoldResource';
import { Alert, Badge, Button, Card, DataTable, FormField, Modal } from '../components/ui';

export interface FormFieldSchema {
  name: string;
  label: string;
  type: 'text' | 'email' | 'tel' | 'textarea' | 'select' | 'checkbox';
  required?: boolean;
  options?: string[];
  max_length?: number;
}

interface WebForm {
  id: number;
  name: string;
  slug: string;
  target_type: string;
  fields_json: string;
  allowed_origins: string;
  double_opt_in: boolean;
  min_submit_seconds: number;
  is_active: boolean;
}

interface Submission {
  id: number;
  status: string;
  is_spam: boolean;
  payload_json: string;
  confirm_token?: string;
}

const DEFAULT_FORM_FIELDS: FormFieldSchema[] = [
  { name: 'first_name', label: 'First name', type: 'text', required: true },
  { name: 'email', label: 'Email', type: 'email', required: true },
  { name: 'notes', label: 'Message', type: 'textarea', required: false },
];

function parseFormFields(raw?: string): FormFieldSchema[] {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

export const FormsPage: React.FC = () => {
  const [subModal, setSubModal] = useState<{ form: WebForm; items: Submission[] } | null>(null);
  const [builderModal, setBuilderModal] = useState<{ form: WebForm; fields: FormFieldSchema[] } | null>(null);
  const [builderErr, setBuilderErr] = useState('');
  const [reloadKey, setReloadKey] = useState(0);

  const openBuilder = (f: WebForm) => {
    const parsed = parseFormFields(f.fields_json);
    setBuilderErr('');
    setBuilderModal({ form: f, fields: parsed.length > 0 ? parsed : [...DEFAULT_FORM_FIELDS] });
  };

  const updateField = (idx: number, patch: Partial<FormFieldSchema>) => {
    if (!builderModal) return;
    const next = builderModal.fields.map((fld, i) => (i === idx ? { ...fld, ...patch } : fld));
    setBuilderModal({ ...builderModal, fields: next });
  };

  const moveField = (idx: number, dir: -1 | 1) => {
    if (!builderModal) return;
    const target = idx + dir;
    if (target < 0 || target >= builderModal.fields.length) return;
    const next = [...builderModal.fields];
    [next[idx], next[target]] = [next[target], next[idx]];
    setBuilderModal({ ...builderModal, fields: next });
  };

  const removeField = (idx: number) => {
    if (!builderModal) return;
    setBuilderModal({ ...builderModal, fields: builderModal.fields.filter((_, i) => i !== idx) });
  };

  const addField = () => {
    if (!builderModal) return;
    const n = builderModal.fields.length + 1;
    setBuilderModal({
      ...builderModal,
      fields: [...builderModal.fields, { name: `field_${n}`, label: `Field ${n}`, type: 'text', required: false }],
    });
  };

  const saveFields = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!builderModal) return;
    setBuilderErr('');
    const cleaned = builderModal.fields.map((f) => ({
      ...f,
      name: f.name.trim().toLowerCase().replace(/[^a-z0-9_]+/g, '_'),
      label: f.label.trim() || f.name.trim(),
    }));
    if (cleaned.some((f) => !f.name)) {
      setBuilderErr('Every field must have a valid key name.');
      return;
    }
    try {
      await api.put(`/forms/${builderModal.form.id}`, { fields_json: JSON.stringify(cleaned) });
      setBuilderModal(null);
      setReloadKey((k) => k + 1);
    } catch (err) {
      setBuilderErr(err instanceof Error ? err.message : 'Failed to save form fields');
    }
  };

  return (
    <>
      <ScaffoldResource<WebForm>
        key={reloadKey}
        title="Web Forms"
        singular="Form"
        endpoint="/forms"
        listKey="forms"
        permPrefix="forms"
        columns={[
          { key: 'name', label: 'Name' },
          { key: 'slug', label: 'Slug' },
          { key: 'target_type', label: 'Target', render: (f) => <Badge variant="primary">{f.target_type}</Badge> },
          { key: 'fields', label: 'Fields', render: (f) => <Badge>{parseFormFields(f.fields_json).length} fields</Badge> },
          { key: 'double_opt_in', label: 'Double Opt-In', render: (f) => (f.double_opt_in ? 'Yes' : 'No') },
          { key: 'public', label: 'Public Page', render: (f) => <Link to={`/public/forms/${f.slug}`}>Open Form</Link> },
        ]}
        fields={[
          { name: 'name', label: 'Form Name', required: true },
          { name: 'slug', label: 'Slug', required: true, placeholder: 'contact-us' },
          { name: 'target_type', label: 'Target Type', type: 'select', defaultValue: 'lead', options: [{ value: 'lead', label: 'Lead' }, { value: 'ticket', label: 'Support Ticket' }] },
          {
            name: 'allowed_origins',
            label: 'Allowed Origins',
            placeholder: 'https://example.com',
            help: 'Comma-separated. Leave empty to accept submissions from any site.',
          },
          {
            name: 'min_submit_seconds',
            label: 'Min Submit Seconds (Time Trap)',
            type: 'number',
            defaultValue: 0,
            help: 'A submission sent faster than this is treated as spam.',
          },
          {
            name: 'double_opt_in',
            label: 'Require Double Opt-In',
            type: 'checkbox',
            defaultValue: false,
            help: 'The visitor confirms by a link sent to the email they entered; the form needs an "email" field.',
          },
          { name: 'is_active', label: 'Active', type: 'checkbox', defaultValue: true },
        ]}
        transformPayload={(raw, editing) => (editing ? raw : { ...raw, fields_json: JSON.stringify(DEFAULT_FORM_FIELDS) })}
        rowActions={[
          {
            label: 'Edit Fields',
            testId: 'form-fields',
            perm: 'forms.edit',
            variant: 'primary',
            onClick: (f) => openBuilder(f),
          },
          {
            label: 'Submissions',
            testId: 'form-submissions',
            onClick: async (f) => {
              const res = await api.get<{ submissions: Submission[] }>(`/forms/${f.id}/submissions`);
              setSubModal({ form: f, items: res.submissions ?? [] });
            },
          },
        ]}
      />

      {builderModal && (
        <Modal
          title={`Form Fields — ${builderModal.form.name}`}
          ariaLabel="Edit Form Fields"
          maxWidth={720}
          headerExtra={
            <Button size="sm" onClick={addField} data-testid="add-form-field-btn">+ Add Field</Button>
          }
        >
          {builderErr && <Alert variant="error">{builderErr}</Alert>}
          <form onSubmit={saveFields}>
            {builderModal.fields.length === 0 ? (
              <div className="muted" style={{ marginBottom: 12 }}>No fields yet. Click "+ Add Field" to build your form.</div>
            ) : (
              builderModal.fields.map((fld, idx) => (
                <Card key={idx} style={{ padding: 12, marginBottom: 10 }} data-testid={`form-field-row-${idx}`}>
                  <div className="grid grid-4" style={{ marginBottom: 8 }}>
                    <FormField
                      id={`fb-label-${idx}`}
                      label="Label"
                      value={fld.label}
                      onChange={(val) => updateField(idx, { label: val })}
                      required
                      style={{ marginBottom: 0 }}
                    />
                    <FormField
                      id={`fb-name-${idx}`}
                      label="Field Key"
                      value={fld.name}
                      onChange={(val) => updateField(idx, { name: val })}
                      required
                      style={{ marginBottom: 0 }}
                    />
                    <FormField
                      id={`fb-type-${idx}`}
                      label="Type"
                      type="select"
                      value={fld.type}
                      onChange={(val) => updateField(idx, { type: val as FormFieldSchema['type'] })}
                      style={{ marginBottom: 0 }}
                      options={[
                        { value: 'text', label: 'Text' },
                        { value: 'email', label: 'Email' },
                        { value: 'tel', label: 'Phone' },
                        { value: 'textarea', label: 'Textarea' },
                        { value: 'select', label: 'Select' },
                        { value: 'checkbox', label: 'Checkbox' },
                      ]}
                    />
                    <div className="row" style={{ alignItems: 'flex-end', paddingBottom: 4 }}>
                      <label className="row" style={{ marginBottom: 0 }}>
                        <input
                          type="checkbox"
                          checked={Boolean(fld.required)}
                          onChange={(e) => updateField(idx, { required: e.target.checked })}
                        />
                        Required
                      </label>
                    </div>
                  </div>
                  {fld.type === 'select' && (
                    <FormField
                      id={`fb-opts-${idx}`}
                      label="Options (comma-separated)"
                      value={(fld.options ?? []).join(', ')}
                      onChange={(val) => updateField(idx, { options: val.split(',').map((s) => s.trim()).filter(Boolean) })}
                      placeholder="Order status, Return, Product question"
                      style={{ marginBottom: 8 }}
                    />
                  )}
                  <div className="row" style={{ justifyContent: 'flex-end' }}>
                    <Button size="sm" disabled={idx === 0} onClick={() => moveField(idx, -1)}>Up</Button>
                    <Button size="sm" disabled={idx === builderModal.fields.length - 1} onClick={() => moveField(idx, 1)}>Down</Button>
                    <Button size="sm" variant="danger" onClick={() => removeField(idx)}>Remove</Button>
                  </div>
                </Card>
              ))
            )}
            <div className="row" style={{ justifyContent: 'flex-end', marginTop: 14 }}>
              <Button onClick={() => setBuilderModal(null)}>Cancel</Button>
              <Button type="submit" variant="primary">Save Fields</Button>
            </div>
          </form>
        </Modal>
      )}

      {subModal && (
        <Modal
          title={`Submissions — ${subModal.form.name}`}
          ariaLabel="Form Submissions"
          footer={<Button onClick={() => setSubModal(null)}>Close</Button>}
        >
          {subModal.items.length === 0 ? (
            <div className="muted">No submissions yet.</div>
          ) : (
            subModal.items.map((s) => (
              <Card key={s.id} style={{ padding: 10, marginBottom: 8 }}>
                <div className="space-between">
                  <Badge variant={s.is_spam ? 'danger' : s.status === 'pending_confirm' ? 'warning' : 'success'}>{s.status}</Badge>
                  {s.status === 'pending_confirm' && s.confirm_token && (
                    <Link to={`/public/forms/confirm/${s.confirm_token}`} data-testid={`confirm-link-${s.id}`}>
                      Confirmation page
                    </Link>
                  )}
                </div>
                <code>{s.payload_json}</code>
              </Card>
            ))
          )}
        </Modal>
      )}
    </>
  );
};

export const PublicFormPage: React.FC = () => {
  const { slug } = useParams<{ slug: string }>();
  const [formTitle, setFormTitle] = useState(slug ?? 'Contact Form');
  const [fields, setFields] = useState<FormFieldSchema[]>([]);
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [honeypot, setHoneypot] = useState('');
  const [loadedAt, setLoadedAt] = useState(0);
  const [loading, setLoading] = useState(true);
  const [missing, setMissing] = useState(false);
  const [outcome, setOutcome] = useState<'' | 'received' | 'confirm'>('');
  const [error, setError] = useState('');
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

  useEffect(() => {
    if (!slug) return;
    setLoading(true);
    api.get<{ form: { name: string; fields_json: string } }>(`/public/forms/${slug}`, { auth: false })
      .then((res) => {
        setFormTitle(res.form.name || slug);
        setFields(parseFormFields(res.form.fields_json));
        setLoadedAt(Date.now());
      })
      .catch(() => setMissing(true))
      .finally(() => setLoading(false));
  }, [slug]);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setFieldErrors({});
    try {
      const res = await api.post<{ requires_confirmation?: boolean }>(`/public/forms/${slug}/submit`, {
        answers,
        _hp: honeypot,
        elapsed_seconds: Math.floor((Date.now() - loadedAt) / 1000),
      }, { auth: false });
      setOutcome(res.requires_confirmation ? 'confirm' : 'received');
    } catch (err) {
      if (err instanceof APIError && err.fieldErrors) {
        setFieldErrors(err.fieldErrors);
        setError('Please check the highlighted fields.');
      } else {
        setError(err instanceof Error ? err.message : 'Submission failed');
      }
    }
  };

  if (loading) return <div className="auth-page muted">Loading form...</div>;

  return (
    <div className="auth-page">
      <Card className="auth-card">
        <h1>{formTitle}</h1>
        {missing ? (
          <Alert variant="error">This form does not exist or is no longer open.</Alert>
        ) : outcome === 'confirm' ? (
          <Alert variant="success">Almost done: we sent you an email. Open its link to confirm your request.</Alert>
        ) : outcome === 'received' ? (
          <Alert variant="success">Thank you! Your submission has been received.</Alert>
        ) : (
          <form onSubmit={onSubmit}>
            {error && <Alert variant="error">{error}</Alert>}
            {fields.map((fld) => (
              <FormField
                key={fld.name}
                id={`pf-${fld.name}`}
                label={`${fld.label}${fld.required ? ' *' : ''}`}
                type={fld.type}
                required={fld.required}
                inlineCheckbox={fld.type === 'checkbox'}
                error={fieldErrors[fld.name]}
                value={answers[fld.name] ?? ''}
                checked={answers[fld.name] === 'true'}
                placeholderOption={fld.type === 'select' ? 'Select...' : undefined}
                options={(fld.options ?? []).map((opt) => ({ value: opt, label: opt }))}
                onChange={(val) => setAnswers((a) => ({ ...a, [fld.name]: val }))}
                onCheckedChange={(checked) => setAnswers((a) => ({ ...a, [fld.name]: checked ? 'true' : 'false' }))}
              />
            ))}
            {/* Spam trap: people never see or reach this input, bots fill it in. */}
            <div className="honeypot" aria-hidden="true">
              <label htmlFor="pf-website">Website</label>
              <input id="pf-website" tabIndex={-1} autoComplete="off" value={honeypot} onChange={(e) => setHoneypot(e.target.value)} />
            </div>
            <Button type="submit" variant="primary" fullWidth>Submit</Button>
          </form>
        )}
      </Card>
    </div>
  );
};

/** The page the link of a double opt-in email opens: one click confirms the request. */
export const PublicFormConfirmPage: React.FC = () => {
  const { token } = useParams<{ token: string }>();
  const [state, setState] = useState<'ask' | 'working' | 'done' | 'invalid'>('ask');

  const confirm = async () => {
    setState('working');
    try {
      await api.post(`/public/forms/confirm/${token}`, undefined, { auth: false });
      setState('done');
    } catch {
      setState('invalid');
    }
  };

  return (
    <div className="auth-page">
      <Card className="auth-card">
        <h1>Confirm your request</h1>
        {state === 'done' ? (
          <Alert variant="success">Thank you! Your request is confirmed.</Alert>
        ) : state === 'invalid' ? (
          <Alert variant="error">This confirmation link is not valid or was already used.</Alert>
        ) : (
          <>
            <p className="muted">Please confirm that you sent this request.</p>
            <Button variant="primary" fullWidth disabled={state === 'working'} onClick={() => void confirm()}>
              {state === 'working' ? 'Confirming...' : 'Confirm my request'}
            </Button>
          </>
        )}
      </Card>
    </div>
  );
};

interface AutomationRule {
  id: number;
  name: string;
  trigger_event: string;
  conditions_json: string;
  steps_json: string;
  is_active: boolean;
}

interface AutomationRun {
  id: number;
  entity_type: string;
  entity_id: number | null;
  dry_run: boolean;
  status: string;
  log_json: string;
  created_at: string;
}

const AUTOMATION_TRIGGERS = [
  { value: 'lead.created', label: 'A lead is created' },
  { value: 'deal.stage_changed', label: 'A deal changes stage' },
  { value: 'ticket.created', label: 'A ticket is created' },
  { value: 'schedule.daily', label: 'Every day (schedule)' },
];

function runLog(run: { log_json: string }): string[] {
  try {
    const parsed: unknown = JSON.parse(run.log_json);
    return Array.isArray(parsed) ? parsed.map(String) : [];
  } catch {
    return [];
  }
}

export const AutomationsPage: React.FC = () => {
  const [runModal, setRunModal] = useState<AutomationRule | null>(null);
  const [history, setHistory] = useState<{ rule: AutomationRule; runs: AutomationRun[] } | null>(null);
  const [entityType, setEntityType] = useState('lead');
  const [entityId, setEntityId] = useState('1');
  const [dryRun, setDryRun] = useState(true);
  const [runOutput, setRunOutput] = useState('');
  const [runError, setRunError] = useState('');

  const execute = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!runModal) return;
    setRunOutput('');
    setRunError('');
    try {
      const res = await api.post<{ run: AutomationRun }>(`/automations/${runModal.id}/run`, {
        entity_type: entityType,
        entity_id: entityType === 'schedule' ? 0 : Number(entityId),
        dry_run: dryRun,
      });
      setRunOutput(`${res.run.status}: ${runLog(res.run).join('; ')}`);
    } catch (err) {
      setRunError(err instanceof Error ? err.message : 'The rule could not be run');
    }
  };

  return (
    <>
      <ScaffoldResource<AutomationRule>
        title="Automations"
        singular="Rule"
        endpoint="/automations"
        listKey="automations"
        permPrefix="automations"
        columns={[
          { key: 'name', label: 'Name' },
          { key: 'trigger_event', label: 'Trigger', render: (r) => <Badge variant="primary">{r.trigger_event}</Badge> },
          { key: 'is_active', label: 'Active', render: (r) => <Badge variant={r.is_active ? 'success' : 'default'}>{r.is_active ? 'Yes' : 'No'}</Badge> },
        ]}
        fields={[
          { name: 'name', label: 'Rule Name', required: true },
          {
            name: 'trigger_event',
            label: 'Runs When',
            type: 'select',
            defaultValue: 'lead.created',
            options: AUTOMATION_TRIGGERS,
            help: 'An active rule runs by itself each time this happens.',
          },
          {
            name: 'conditions_json',
            label: 'Condition (JSON)',
            type: 'textarea',
            defaultValue: '{}',
            help: 'Optional, e.g. {"field":"stage","equals":"won"}. Fields: lead status, source; deal stage; ticket priority, status.',
          },
          {
            name: 'steps_json',
            label: 'Steps (JSON)',
            type: 'textarea',
            defaultValue: '[{"type":"create_task","title":"Follow up"}]',
            help: 'Step types: create_task (title, body, user_id), notify_user (title, body, user_id), assign_owner (user_id).',
          },
          { name: 'is_active', label: 'Active', type: 'checkbox', defaultValue: true },
        ]}
        rowActions={[
          {
            label: 'Run / Dry-Run',
            testId: 'run-automation',
            perm: 'automations.edit',
            variant: 'primary',
            onClick: (r) => {
              setRunOutput('');
              setRunError('');
              setEntityType(r.trigger_event === 'schedule.daily' ? 'schedule' : r.trigger_event.split('.')[0]);
              setRunModal(r);
            },
          },
          {
            label: 'History',
            testId: 'automation-history',
            onClick: async (r) => {
              const res = await api.get<{ runs: AutomationRun[] }>(`/automations/${r.id}/runs`);
              setHistory({ rule: r, runs: res.runs ?? [] });
            },
          },
        ]}
      />

      {runModal && (
        <Modal title={`Run — ${runModal.name}`} ariaLabel="Run Automation Rule">
          {runOutput && <Alert variant="success" data-testid="automation-run-output">{runOutput}</Alert>}
          {runError && <Alert variant="error">{runError}</Alert>}
          <form onSubmit={execute}>
            <FormField
              id="auto-type"
              label="Run On"
              type="select"
              value={entityType}
              onChange={setEntityType}
              options={[
                { value: 'lead', label: 'A lead' },
                { value: 'deal', label: 'A deal' },
                { value: 'ticket', label: 'A ticket' },
                { value: 'schedule', label: 'No record (schedule)' },
              ]}
            />
            {entityType !== 'schedule' && (
              <FormField id="auto-id" label="Record ID" type="number" value={entityId} onChange={setEntityId} required />
            )}
            <FormField
              id="auto-dry"
              label="Dry run (simulate without modifying records)"
              type="checkbox"
              inlineCheckbox
              checked={dryRun}
              onCheckedChange={setDryRun}
            />
            <div className="row" style={{ justifyContent: 'flex-end' }}>
              <Button onClick={() => setRunModal(null)}>Close</Button>
              <Button type="submit" variant="primary">Execute Rule</Button>
            </div>
          </form>
        </Modal>
      )}

      {history && (
        <Modal
          title={`History — ${history.rule.name}`}
          ariaLabel="Automation Run History"
          maxWidth={820}
          footer={<Button onClick={() => setHistory(null)}>Close</Button>}
        >
          <DataTable<AutomationRun>
            columns={[
              { key: 'created_at', label: 'When', render: (r) => new Date(r.created_at).toLocaleString() },
              { key: 'record', label: 'Record', render: (r) => (r.entity_id ? `${r.entity_type} #${r.entity_id}` : r.entity_type) },
              {
                key: 'status',
                label: 'Outcome',
                render: (r) => (
                  <Badge variant={r.status === 'completed' ? 'success' : 'default'}>{r.dry_run ? `${r.status} (dry run)` : r.status}</Badge>
                ),
              },
              { key: 'log', label: 'What happened', render: (r) => runLog(r).join('; ') },
            ]}
            rows={history.runs}
            getRowKey={(r) => r.id}
            getRowTestId={(r) => `automation-run-${r.id}`}
            emptyText="This rule has not run yet."
          />
        </Modal>
      )}
    </>
  );
};

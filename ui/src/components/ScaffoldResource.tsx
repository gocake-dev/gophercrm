import React, { useCallback, useEffect, useState } from 'react';
import { api, APIError, buildQuery, PagingMeta } from '../api/client';
import { useAuth } from '../auth/AuthContext';
import { Alert, Button, Card, CheckboxGroup, DataTable, FormField, Modal } from './ui';

export interface FieldDef {
  name: string;
  label: string;
  /** 'checkboxes' holds a string[] of the ticked options' values. */
  type?: 'text' | 'email' | 'number' | 'select' | 'textarea' | 'checkbox' | 'checkboxes';
  required?: boolean;
  options?: Array<{ value: string; label: string }>;
  defaultValue?: string | number | boolean | string[];
  placeholder?: string;
  help?: React.ReactNode;
  /** The field's form value for a record being edited, when it is not the record's property of the same name. */
  fromRecord?: (record: Record<string, unknown>) => unknown;
}

export interface FilterDef {
  param: string;
  label: string;
  type: 'search' | 'select';
  options?: Array<{ value: string; label: string }>;
}

export interface ColumnDef<T> {
  key: string;
  label: string;
  render?: (item: T) => React.ReactNode;
}

export interface RowAction<T> {
  label: string;
  testId?: string;
  perm?: string;
  variant?: 'default' | 'primary' | 'danger';
  visible?: (item: T) => boolean;
  onClick: (item: T, reload: () => Promise<void>, setBanner: (msg: string) => void) => Promise<void> | void;
}

export interface ScaffoldResourceProps<T extends { id: number }> {
  title: string;
  singular: string;
  endpoint: string;
  listKey: string;
  permPrefix: string;
  columns: ColumnDef<T>[];
  fields: FieldDef[];
  filters?: FilterDef[];
  rowActions?: RowAction<T>[];
  allowCreate?: boolean;
  allowEdit?: boolean;
  allowDelete?: boolean;
  headerExtra?: React.ReactNode;
  /** Adjusts the payload before it is sent; editing is the record being edited, null for a new one. */
  transformPayload?: (raw: Record<string, unknown>, editing: T | null) => Record<string, unknown>;
}

function emptyValue(f: FieldDef): unknown {
  if (f.type === 'checkbox') return false;
  return f.type === 'checkboxes' ? [] : '';
}

export function ScaffoldResource<T extends { id: number }>({
  title,
  singular,
  endpoint,
  listKey,
  permPrefix,
  columns,
  fields,
  filters = [],
  rowActions = [],
  allowCreate = true,
  allowEdit = true,
  allowDelete = true,
  headerExtra,
  transformPayload,
}: ScaffoldResourceProps<T>) {
  const { can } = useAuth();
  const [items, setItems] = useState<T[]>([]);
  const [paging, setPaging] = useState<PagingMeta | null>(null);
  const [filterVals, setFilterVals] = useState<Record<string, string>>({});
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [banner, setBanner] = useState('');
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<T | null>(null);
  const [formState, setFormState] = useState<Record<string, unknown>>({});
  const [formError, setFormError] = useState('');
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const qs = buildQuery({ ...filterVals, page });
      const res = await api.get<Record<string, unknown>>(`${endpoint}${qs}`);
      let list = res[listKey] as T[] | undefined;
      if (!Array.isArray(list)) {
        const fallback = Object.values(res).find((v) => Array.isArray(v));
        list = (fallback as T[] | undefined) ?? [];
      }
      setItems(list);
      setPaging((res.paging as PagingMeta) ?? null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load data');
    } finally {
      setLoading(false);
    }
  }, [endpoint, listKey, filterVals, page]);

  useEffect(() => {
    void load();
  }, [load]);

  const openCreate = () => {
    const init: Record<string, unknown> = {};
    for (const f of fields) {
      init[f.name] = f.defaultValue ?? emptyValue(f);
    }
    setEditing(null);
    setFormState(init);
    setFormError('');
    setModalOpen(true);
  };

  const openEdit = (item: T) => {
    const rec = item as unknown as Record<string, unknown>;
    const init: Record<string, unknown> = {};
    for (const f of fields) {
      init[f.name] = (f.fromRecord ? f.fromRecord(rec) : rec[f.name]) ?? emptyValue(f);
    }
    setEditing(item);
    setFormState(init);
    setFormError('');
    setModalOpen(true);
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setFormError('');
    try {
      const payload: Record<string, unknown> = {};
      for (const f of fields) {
        const val = formState[f.name];
        if (f.type === 'number') {
          if (val !== '' && val !== undefined && val !== null) payload[f.name] = Number(val);
        } else if (f.type === 'checkbox') {
          payload[f.name] = Boolean(val);
        } else if (f.type === 'checkboxes') {
          payload[f.name] = Array.isArray(val) ? val : [];
        } else if (val !== undefined) {
          payload[f.name] = val;
        }
      }
      const finalPayload = transformPayload ? transformPayload(payload, editing) : payload;
      if (editing) {
        await api.put(`${endpoint}/${editing.id}`, finalPayload);
        setBanner(`${singular} updated.`);
      } else {
        await api.post(endpoint, finalPayload);
        setBanner(`${singular} created.`);
      }
      setModalOpen(false);
      await load();
    } catch (err) {
      setFormError(err instanceof APIError ? err.message : 'Save failed');
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (item: T) => {
    setError('');
    try {
      await api.delete(`${endpoint}/${item.id}`);
      setBanner(`${singular} deleted.`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Delete failed');
    }
  };

  const canAdd = allowCreate && can(`${permPrefix}.add`);
  const canEdit = allowEdit && can(`${permPrefix}.edit`);
  const canDelete = allowDelete && can(`${permPrefix}.delete`);

  return (
    <div>
      <div className="space-between" style={{ marginBottom: 16 }}>
        <h1>{title}</h1>
        <div className="row">
          {headerExtra}
          {canAdd && (
            <Button variant="primary" onClick={openCreate} data-testid={`new-${permPrefix}-btn`}>
              + New {singular}
            </Button>
          )}
        </div>
      </div>

      {banner && <Alert variant="success">{banner}</Alert>}
      {error && <Alert variant="error">{error}</Alert>}

      {filters.length > 0 && (
        <Card>
          <div className="row">
            {filters.map((f) => (
              <div key={f.param} style={{ minWidth: 180, flex: '0 1 220px' }}>
                {f.type === 'search' ? (
                  <input
                    type="search"
                    placeholder={`Search ${f.label.toLowerCase()}...`}
                    aria-label={f.label}
                    value={filterVals[f.param] ?? ''}
                    onChange={(e) => {
                      setPage(1);
                      setFilterVals((prev) => ({ ...prev, [f.param]: e.target.value }));
                    }}
                  />
                ) : (
                  <select
                    aria-label={f.label}
                    value={filterVals[f.param] ?? ''}
                    onChange={(e) => {
                      setPage(1);
                      setFilterVals((prev) => ({ ...prev, [f.param]: e.target.value }));
                    }}
                  >
                    <option value="">All {f.label}</option>
                    {f.options?.map((o) => (
                      <option key={o.value} value={o.value}>{o.label}</option>
                    ))}
                  </select>
                )}
              </div>
            ))}
          </div>
        </Card>
      )}

      <Card>
        <DataTable<T>
          columns={columns}
          rows={items}
          getRowKey={(item) => item.id}
          getRowTestId={(item) => `row-${item.id}`}
          loading={loading}
          loadingText={`Loading ${title.toLowerCase()}...`}
          emptyText={`No ${title.toLowerCase()} found.`}
          emptyTestId="empty-state"
          paging={paging}
          page={page}
          onPageChange={setPage}
          renderActions={(item) => (
            <div className="row">
              {rowActions.map((act) => {
                if (act.perm && !can(act.perm)) return null;
                if (act.visible && !act.visible(item)) return null;
                return (
                  <Button
                    key={act.label}
                    size="sm"
                    variant={act.variant ?? 'default'}
                    data-testid={act.testId ? `${act.testId}-${item.id}` : undefined}
                    onClick={async () => {
                      setError('');
                      try {
                        await act.onClick(item, load, setBanner);
                      } catch (err) {
                        setError(err instanceof Error ? err.message : 'Action failed');
                      }
                    }}
                  >
                    {act.label}
                  </Button>
                );
              })}
              {canEdit && (
                <Button size="sm" onClick={() => openEdit(item)}>
                  Edit
                </Button>
              )}
              {canDelete && (
                <Button size="sm" variant="danger" onClick={() => void handleDelete(item)}>
                  Delete
                </Button>
              )}
            </div>
          )}
        />
      </Card>

      <Modal
        open={modalOpen}
        title={editing ? `Edit ${singular}` : `New ${singular}`}
        ariaLabel={`${editing ? 'Edit' : 'New'} ${singular}`}
      >
        {formError && <Alert variant="error">{formError}</Alert>}
        <form onSubmit={handleSubmit}>
          {fields.map((f) => f.type === 'checkboxes' ? (
            <CheckboxGroup
              key={f.name}
              id={`field-${f.name}`}
              label={f.label}
              options={f.options ?? []}
              help={f.help}
              values={Array.isArray(formState[f.name]) ? (formState[f.name] as string[]) : []}
              onChange={(values) => setFormState((s) => ({ ...s, [f.name]: values }))}
            />
          ) : (
            <FormField
              key={f.name}
              id={`field-${f.name}`}
              label={f.label}
              type={f.type ?? 'text'}
              required={f.required}
              placeholder={f.placeholder}
              options={f.options}
              help={f.help}
              value={f.type === 'checkbox' ? undefined : String(formState[f.name] ?? '')}
              checked={f.type === 'checkbox' ? Boolean(formState[f.name]) : undefined}
              onChange={(val) => setFormState((s) => ({ ...s, [f.name]: val }))}
              onCheckedChange={(checked) => setFormState((s) => ({ ...s, [f.name]: checked }))}
            />
          ))}
          <div className="row" style={{ justifyContent: 'flex-end', marginTop: 16 }}>
            <Button onClick={() => setModalOpen(false)}>Cancel</Button>
            <Button type="submit" variant="primary" disabled={saving}>
              {saving ? 'Saving...' : editing ? 'Save Changes' : `Create ${singular}`}
            </Button>
          </div>
        </form>
      </Modal>
    </div>
  );
}

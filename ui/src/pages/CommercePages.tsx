import React, { useCallback, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api } from '../api/client';
import { ScaffoldResource } from '../components/ScaffoldResource';
import { Alert, Badge, Button, Card, DataTable, FormField, Modal } from '../components/ui';
import { formatMoney } from './DashboardPage';

interface Product {
  id: number;
  name: string;
  sku: string;
  unit_price_minor: number;
  currency: string;
  tax_rate_bps: number;
  is_active: boolean;
}

export const ProductsPage: React.FC = () => (
  <ScaffoldResource<Product>
    title="Products"
    singular="Product"
    endpoint="/products"
    listKey="products"
    permPrefix="products"
    filters={[{ param: 'search', label: 'Name', type: 'search' }]}
    columns={[
      { key: 'name', label: 'Name' },
      { key: 'sku', label: 'SKU' },
      { key: 'unit_price_minor', label: 'Price', render: (p) => formatMoney(p.unit_price_minor, p.currency) },
      { key: 'tax_rate_bps', label: 'Tax', render: (p) => `${(p.tax_rate_bps / 100).toFixed(2)}%` },
      { key: 'is_active', label: 'Active', render: (p) => <Badge variant={p.is_active ? 'success' : 'default'}>{p.is_active ? 'Yes' : 'No'}</Badge> },
    ]}
    fields={[
      { name: 'name', label: 'Name', required: true },
      { name: 'sku', label: 'SKU', required: true },
      { name: 'unit_price_minor', label: 'Unit Price (minor units)', type: 'number', defaultValue: 0 },
      { name: 'currency', label: 'Currency', defaultValue: 'USD' },
      { name: 'tax_rate_bps', label: 'Tax Rate (bps, e.g. 1900 = 19%)', type: 'number', defaultValue: 0 },
      { name: 'is_active', label: 'Active', type: 'checkbox', defaultValue: true },
    ]}
  />
);

interface Quote {
  id: number;
  quote_number: string;
  title: string;
  status: string;
  currency: string;
  subtotal_minor: number;
  tax_minor: number;
  total_minor: number;
  public_token: string;
}

interface QuoteLine {
  id?: number;
  product_id?: number;
  name: string;
  quantity_milli: number;
  unit_price_minor: number;
  discount_bps: number;
  tax_rate_bps: number;
  net_minor?: number;
  tax_minor?: number;
  gross_minor?: number;
}

export const QuotesPage: React.FC = () => {
  const [lineModal, setLineModal] = useState<{ quote: Quote; lines: QuoteLine[] } | null>(null);
  const [lineName, setLineName] = useState('');
  const [qty, setQty] = useState('1');
  const [unitPrice, setUnitPrice] = useState('10000');
  const [discountPct, setDiscountPct] = useState('0');
  const [taxPct, setTaxPct] = useState('0');
  const [lineErr, setLineErr] = useState('');
  const [reloadKey, setReloadKey] = useState(0);

  const openLines = async (q: Quote) => {
    const res = await api.get<{ quote: Quote; lines: QuoteLine[] }>(`/quotes/${q.id}/lines`);
    setLineModal({ quote: res.quote, lines: res.lines ?? [] });
    setLineErr('');
  };

  const addLineAndSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!lineModal) return;
    setLineErr('');
    const nextLines = [
      ...lineModal.lines.map((l) => ({
        name: l.name,
        quantity_milli: l.quantity_milli,
        unit_price_minor: l.unit_price_minor,
        discount_bps: l.discount_bps,
        tax_rate_bps: l.tax_rate_bps,
      })),
      {
        name: lineName.trim(),
        quantity_milli: Math.round(parseFloat(qty || '1') * 1000),
        unit_price_minor: parseInt(unitPrice || '0', 10),
        discount_bps: Math.round(parseFloat(discountPct || '0') * 100),
        tax_rate_bps: Math.round(parseFloat(taxPct || '0') * 100),
      },
    ];
    try {
      const res = await api.put<{ quote: Quote; lines: QuoteLine[] }>(`/quotes/${lineModal.quote.id}/lines`, { lines: nextLines });
      setLineModal({ quote: res.quote, lines: res.lines ?? [] });
      setLineName('');
      setQty('1');
      setReloadKey((k) => k + 1);
    } catch (err) {
      setLineErr(err instanceof Error ? err.message : 'Failed to save lines');
    }
  };

  return (
    <>
      <ScaffoldResource<Quote>
        key={reloadKey}
        title="Quotes"
        singular="Quote"
        endpoint="/quotes"
        listKey="quotes"
        permPrefix="quotes"
        filters={[
          { param: 'search', label: 'Title', type: 'search' },
          { param: 'status', label: 'Status', type: 'select', options: ['draft', 'sent', 'accepted', 'rejected', 'expired'].map((v) => ({ value: v, label: v })) },
        ]}
        columns={[
          { key: 'quote_number', label: 'Number' },
          { key: 'title', label: 'Title' },
          { key: 'status', label: 'Status', render: (q) => <Badge variant={q.status === 'accepted' ? 'success' : q.status === 'rejected' ? 'danger' : 'primary'}>{q.status}</Badge> },
          { key: 'total_minor', label: 'Total', render: (q) => formatMoney(q.total_minor, q.currency) },
          { key: 'public_token', label: 'Client Page', render: (q) => <Link to={`/public/quotes/${q.public_token}`}>Open Link</Link> },
        ]}
        fields={[
          { name: 'title', label: 'Title', required: true },
          { name: 'currency', label: 'Currency', defaultValue: 'USD' },
          { name: 'valid_until', label: 'Valid Until', placeholder: '2026-12-31' },
          { name: 'notes', label: 'Notes', type: 'textarea' },
        ]}
        rowActions={[
          { label: 'Lines', testId: 'quote-lines', onClick: (q) => openLines(q) },
          {
            label: 'Send',
            testId: 'quote-send',
            perm: 'quotes.edit',
            variant: 'primary',
            visible: (q) => q.status === 'draft',
            onClick: async (q, reload, setBanner) => {
              await api.post(`/quotes/${q.id}/transition`, { status: 'sent' });
              setBanner(`Quote ${q.quote_number} marked as sent.`);
              await reload();
            },
          },
        ]}
      />

      {lineModal && (
        <Modal
          title={`${lineModal.quote.quote_number} — Lines (${lineModal.quote.status})`}
          ariaLabel="Quote Lines"
          footer={<Button onClick={() => setLineModal(null)}>Close</Button>}
        >
          <div className="row" style={{ marginBottom: 12 }}>
            <Badge data-testid="quote-subtotal">Subtotal: {formatMoney(lineModal.quote.subtotal_minor, lineModal.quote.currency)}</Badge>
            <Badge data-testid="quote-tax">Tax: {formatMoney(lineModal.quote.tax_minor, lineModal.quote.currency)}</Badge>
            <Badge variant="primary" data-testid="quote-total">Total: {formatMoney(lineModal.quote.total_minor, lineModal.quote.currency)}</Badge>
          </div>
          {lineErr && <Alert variant="error">{lineErr}</Alert>}
          <div style={{ marginBottom: 14 }}>
            {lineModal.lines.length === 0 ? (
              <div className="muted">No line items yet.</div>
            ) : (
              lineModal.lines.map((l, i) => (
                <div key={l.id ?? i} className="space-between" style={{ padding: '6px 0', borderBottom: '1px solid var(--border)' }}>
                  <span>{l.name} ({(l.quantity_milli / 1000).toFixed(3)} &times; {formatMoney(l.unit_price_minor, lineModal.quote.currency)})</span>
                  <strong>{formatMoney(l.gross_minor ?? 0, lineModal.quote.currency)}</strong>
                </div>
              ))
            )}
          </div>
          {lineModal.quote.status === 'draft' && (
            <form onSubmit={addLineAndSave}>
              <FormField id="ql-name" label="Line Description" value={lineName} onChange={setLineName} required />
              <div className="grid grid-4">
                <FormField id="ql-qty" label="Quantity" type="number" step="0.001" value={qty} onChange={setQty} required />
                <FormField id="ql-price" label="Unit Minor" type="number" value={unitPrice} onChange={setUnitPrice} required />
                <FormField id="ql-disc" label="Discount %" type="number" step="0.01" value={discountPct} onChange={setDiscountPct} />
                <FormField id="ql-tax" label="Tax %" type="number" step="0.01" value={taxPct} onChange={setTaxPct} />
              </div>
              <div className="row" style={{ justifyContent: 'flex-end' }}>
                <Button type="submit" variant="primary" size="sm">Add Line</Button>
              </div>
            </form>
          )}
        </Modal>
      )}
    </>
  );
};

export const PublicQuotePage: React.FC = () => {
  const { token } = useParams<{ token: string }>();
  const [data, setData] = useState<{ quote: Quote; lines: QuoteLine[] } | null>(null);
  const [error, setError] = useState('');
  const [statusMsg, setStatusMsg] = useState('');

  const load = useCallback(async () => {
    if (!token) return;
    try {
      const res = await api.get<{ quote: Quote; lines: QuoteLine[] }>(`/public/quotes/${token}`, { auth: false });
      setData(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Quote not found');
    }
  }, [token]);

  useEffect(() => {
    void load();
  }, [load]);

  const respond = async (decision: 'accepted' | 'rejected') => {
    if (!token) return;
    setError('');
    try {
      await api.post(`/public/quotes/${token}/respond`, { decision }, { auth: false });
      setStatusMsg(`Quote ${decision}.`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to submit decision');
    }
  };

  if (error && !data) return <div className="auth-page"><div className="card auth-card alert alert-error">{error}</div></div>;
  if (!data) return <div className="auth-page"><div className="muted">Loading quote...</div></div>;

  return (
    <div className="auth-page">
      <Card style={{ width: '100%', maxWidth: 640 }}>
        <div className="space-between">
          <h1>{data.quote.title}</h1>
          <Badge variant="primary" data-testid="public-quote-status">{data.quote.status}</Badge>
        </div>
        <div className="muted" style={{ marginBottom: 14 }}>{data.quote.quote_number}</div>
        {statusMsg && <Alert variant="success">{statusMsg}</Alert>}
        {error && <Alert variant="error">{error}</Alert>}
        <DataTable<QuoteLine>
          rows={data.lines}
          getRowKey={(l, idx) => l.id ?? idx}
          emptyText="No line items."
          tableStyle={{ marginBottom: 14 }}
          columns={[
            { key: 'name', label: 'Item' },
            { key: 'quantity_milli', label: 'Qty', render: (l) => (l.quantity_milli / 1000).toFixed(3) },
            { key: 'net_minor', label: 'Net', render: (l) => formatMoney(l.net_minor ?? 0, data.quote.currency) },
            { key: 'tax_minor', label: 'Tax', render: (l) => formatMoney(l.tax_minor ?? 0, data.quote.currency) },
            { key: 'gross_minor', label: 'Gross', render: (l) => formatMoney(l.gross_minor ?? 0, data.quote.currency) },
          ]}
        />
        <div className="space-between" style={{ marginBottom: 16 }}>
          <span>Subtotal: {formatMoney(data.quote.subtotal_minor, data.quote.currency)} | Tax: {formatMoney(data.quote.tax_minor, data.quote.currency)}</span>
          <strong data-testid="public-quote-total">Total: {formatMoney(data.quote.total_minor, data.quote.currency)}</strong>
        </div>
        {data.quote.status === 'sent' && (
          <div className="row" style={{ justifyContent: 'flex-end' }}>
            <Button variant="danger" onClick={() => void respond('rejected')}>Decline Quote</Button>
            <Button variant="primary" onClick={() => void respond('accepted')}>Accept Quote</Button>
          </div>
        )}
      </Card>
    </div>
  );
};

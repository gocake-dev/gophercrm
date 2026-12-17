import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api/client';
import { useAuth } from '../auth/AuthContext';
import { ScaffoldResource } from '../components/ScaffoldResource';
import { Alert, Badge, Button, Card, DataTable, FormField, KPICard, Modal } from '../components/ui';

interface AEOProfile {
  id?: number;
  brand_name: string;
  description: string;
  aliases_json: string;
  domains_json: string;
  competitors_json: string;
  generation_engine: string;
}

interface AEOEngineStat {
  engine: string;
  total_answers: number;
  brand_mentions: number;
  visibility_pct: number;
}

interface AEOCitationStat {
  domain: string;
  citations: number;
  with_brand_mention: number;
  is_owned_brand_domain: boolean;
}

interface AEODashboardData {
  profile: AEOProfile | null;
  total_answers: number;
  brand_mentions: number;
  visibility_pct: number;
  engines: AEOEngineStat[];
  share_of_voice: Record<string, number>;
  citations: AEOCitationStat[];
  recent_runs: Array<{ id: number; status: string; total_queries: number; created_at: string }>;
}

export const AEODashboardPage: React.FC = () => {
  const { can } = useAuth();
  const [data, setData] = useState<AEODashboardData | null>(null);
  const [error, setError] = useState('');
  const [banner, setBanner] = useState('');
  const [running, setRunning] = useState(false);

  const load = useCallback(async () => {
    setError('');
    try {
      const res = await api.get<AEODashboardData>('/aeo/dashboard');
      setData(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load GEO dashboard');
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const startRun = async () => {
    setRunning(true);
    setError('');
    try {
      const res = await api.post<{ run: { id: number; total_queries: number } }>('/aeo/runs');
      setBanner(`Visibility run #${res.run.id} completed (${res.run.total_queries} answers recorded).`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Run failed');
    } finally {
      setRunning(false);
    }
  };

  if (!data && !error) return <div className="muted">Loading GEO / AEO visibility...</div>;

  return (
    <div>
      <div className="space-between" style={{ marginBottom: 16 }}>
        <h1>GEO / Answer-Engine Visibility</h1>
        <div className="row">
          <Link to="/aeo/prompts" className="btn">Prompts</Link>
          <Link to="/aeo/citations" className="btn">Citations</Link>
          <Link to="/aeo/settings" className="btn">Brand &amp; Providers</Link>
          {can('aeo.manage') && (
            <Button variant="primary" disabled={running} onClick={() => void startRun()} data-testid="aeo-run-btn">
              {running ? 'Running...' : 'Run Visibility Check'}
            </Button>
          )}
        </div>
      </div>

      {banner && <Alert variant="success">{banner}</Alert>}
      {error && <Alert variant="error">{error}</Alert>}

      {data && (
        <>
          <div className="grid grid-4" style={{ marginBottom: 16 }}>
            <KPICard label="Tracked Brand" value={data.profile?.brand_name || 'Not configured'} compactValue testId="aeo-brand-kpi" />
            <KPICard label="Overall Visibility" value={`${Math.round(data.visibility_pct)}%`} testId="aeo-visibility-kpi" />
            <KPICard label="Brand Mentions" value={`${data.brand_mentions} / ${data.total_answers}`} />
            <KPICard label="Cited Domains" value={data.citations?.length ?? 0} />
          </div>

          <div className="grid grid-4">
            <Card title="Visibility by Answer Engine" style={{ gridColumn: 'span 2' }}>
              <DataTable<AEOEngineStat>
                rows={data.engines ?? []}
                getRowKey={(e) => e.engine}
                emptyText="No runs recorded yet. Configure your brand profile and prompts, then start a run."
                columns={[
                  { key: 'engine', label: 'Engine', render: (e) => <span style={{ textTransform: 'capitalize', fontWeight: 600 }}>{e.engine}</span> },
                  { key: 'brand_mentions', label: 'Mentions' },
                  { key: 'total_answers', label: 'Answers' },
                  { key: 'visibility_pct', label: 'Visibility', render: (e) => <Badge variant="primary">{Math.round(e.visibility_pct)}%</Badge> },
                ]}
              />
            </Card>

            <Card title="Share of Voice vs. Competitors" style={{ gridColumn: 'span 2' }}>
              {Object.keys(data.share_of_voice ?? {}).length === 0 ? (
                <div className="muted">No mention data yet.</div>
              ) : (
                Object.entries(data.share_of_voice)
                  .sort((a, b) => b[1] - a[1])
                  .map(([name, pct]) => (
                    <div key={name} className="space-between" style={{ padding: '6px 0', borderBottom: '1px solid var(--border)' }}>
                      <span>{name}</span>
                      <Badge variant={name === data.profile?.brand_name ? 'success' : 'default'}>{Math.round(pct)}%</Badge>
                    </div>
                  ))
              )}
            </Card>
          </div>
        </>
      )}
    </div>
  );
};

interface AEOPrompt {
  id: number;
  prompt_text: string;
  category: string;
  is_active: boolean;
}

interface AEOAnswer {
  id: number;
  engine: string;
  answer_text: string;
  brand_mentioned: boolean;
  mention_position: number;
  citations_json: string;
}

export const AEOPromptsPage: React.FC = () => {
  const [ansModal, setAnsModal] = useState<{ prompt: AEOPrompt; answers: AEOAnswer[] } | null>(null);

  return (
    <>
      <ScaffoldResource<AEOPrompt>
        title="GEO Tracked Prompts"
        singular="Prompt"
        endpoint="/aeo/prompts"
        listKey="aeoPrompts"
        permPrefix="aeo_prompts"
        headerExtra={<Link to="/aeo" className="btn">GEO Dashboard</Link>}
        filters={[
          { param: 'search', label: 'Prompt', type: 'search' },
          { param: 'category', label: 'Category', type: 'select', options: ['buying', 'comparison', 'technical', 'brand'].map((v) => ({ value: v, label: v })) },
        ]}
        columns={[
          { key: 'prompt_text', label: 'Buyer Question' },
          { key: 'category', label: 'Category', render: (p) => <Badge>{p.category}</Badge> },
          { key: 'is_active', label: 'Active', render: (p) => <Badge variant={p.is_active ? 'success' : 'default'}>{p.is_active ? 'Yes' : 'No'}</Badge> },
        ]}
        fields={[
          { name: 'prompt_text', label: 'Prompt Question', type: 'textarea', required: true },
          { name: 'category', label: 'Category', type: 'select', defaultValue: 'buying', options: ['buying', 'comparison', 'technical', 'brand'].map((v) => ({ value: v, label: v })) },
          { name: 'is_active', label: 'Active', type: 'checkbox', defaultValue: true },
        ]}
        rowActions={[
          {
            label: 'Answers',
            testId: 'aeo-answers',
            onClick: async (p) => {
              const res = await api.get<{ answers: AEOAnswer[] }>(`/aeo/prompts/${p.id}/answers`);
              setAnsModal({ prompt: p, answers: res.answers ?? [] });
            },
          },
        ]}
      />

      {ansModal && (
        <Modal
          title={`Answers — ${ansModal.prompt.prompt_text}`}
          ariaLabel="Recorded Engine Answers"
          footer={<Button onClick={() => setAnsModal(null)}>Close</Button>}
        >
          {ansModal.answers.length === 0 ? (
            <div className="muted">No answers recorded yet. Start a visibility run from the GEO Dashboard.</div>
          ) : (
            ansModal.answers.map((a) => (
              <Card key={a.id} style={{ padding: 12, marginBottom: 8 }}>
                <div className="space-between" style={{ marginBottom: 6 }}>
                  <strong style={{ textTransform: 'capitalize' }}>{a.engine}</strong>
                  <Badge variant={a.brand_mentioned ? 'success' : 'danger'}>
                    {a.brand_mentioned ? `Mentioned (#${a.mention_position})` : 'Not Mentioned'}
                  </Badge>
                </div>
                <div style={{ fontSize: 13 }}>{a.answer_text}</div>
              </Card>
            ))
          )}
        </Modal>
      )}
    </>
  );
};

export const AEOCitationsPage: React.FC = () => {
  const [citations, setCitations] = useState<AEOCitationStat[]>([]);

  useEffect(() => {
    api.get<AEODashboardData>('/aeo/dashboard').then((res) => setCitations(res.citations ?? [])).catch(() => {});
  }, []);

  return (
    <div>
      <div className="space-between" style={{ marginBottom: 16 }}>
        <h1>GEO Cited Domains</h1>
        <Link to="/aeo" className="btn">GEO Dashboard</Link>
      </div>
      <Card>
        <DataTable<AEOCitationStat>
          rows={citations}
          getRowKey={(c) => c.domain}
          emptyText="No citations recorded yet."
          columns={[
            { key: 'domain', label: 'Domain', render: (c) => <strong>{c.domain}</strong> },
            { key: 'citations', label: 'Total Citations' },
            { key: 'with_brand_mention', label: 'With Brand Mention' },
            { key: 'is_owned_brand_domain', label: 'Ownership', render: (c) => <Badge variant={c.is_owned_brand_domain ? 'success' : 'default'}>{c.is_owned_brand_domain ? 'Owned' : 'Third-party'}</Badge> },
          ]}
        />
      </Card>
    </div>
  );
};

interface AEOProvider {
  engine: string;
  model_override: string;
  base_url_override: string;
  is_configured: boolean;
}

function parseList(raw?: string): string {
  if (!raw) return '';
  try {
    const arr = JSON.parse(raw) as string[];
    return Array.isArray(arr) ? arr.join(', ') : '';
  } catch {
    return '';
  }
}

function splitCSV(raw: string): string[] {
  return raw.split(',').map((s) => s.trim()).filter(Boolean);
}

export const AEOSettingsPage: React.FC = () => {
  const { can } = useAuth();
  const [brandName, setBrandName] = useState('');
  const [description, setDescription] = useState('');
  const [aliases, setAliases] = useState('');
  const [domains, setDomains] = useState('');
  const [competitors, setCompetitors] = useState('');
  const [genEngine, setGenEngine] = useState('anthropic');
  const [providers, setProviders] = useState<AEOProvider[]>([]);
  const [keyDrafts, setKeyDrafts] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState('');
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    try {
      const pRes = await api.get<{ profile: AEOProfile | null }>('/aeo/profile');
      if (pRes.profile) {
        setBrandName(pRes.profile.brand_name);
        setDescription(pRes.profile.description);
        setAliases(parseList(pRes.profile.aliases_json));
        setDomains(parseList(pRes.profile.domains_json));
        setCompetitors(parseList(pRes.profile.competitors_json));
        setGenEngine(pRes.profile.generation_engine || 'anthropic');
      }
      if (can('settings.index')) {
        const provRes = await api.get<{ providers: AEOProvider[] }>('/aeo/providers');
        setProviders(provRes.providers ?? []);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load GEO settings');
    }
  }, [can]);

  useEffect(() => {
    void load();
  }, [load]);

  const saveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    try {
      await api.put('/aeo/profile', {
        brand_name: brandName.trim(),
        description: description.trim(),
        aliases: splitCSV(aliases),
        domains: splitCSV(domains),
        competitors: splitCSV(competitors),
        generation_engine: genEngine,
      });
      setBanner('GEO brand profile saved.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save profile');
    }
  };

  const saveProvider = async (engine: string) => {
    setError('');
    try {
      await api.put(`/aeo/providers/${engine}`, { api_key: keyDrafts[engine] ?? '' });
      setKeyDrafts((p) => ({ ...p, [engine]: '' }));
      setBanner(`Encrypted API key saved for ${engine}.`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save provider');
    }
  };

  return (
    <div>
      <div className="space-between" style={{ marginBottom: 16 }}>
        <h1>GEO / AEO Settings</h1>
        <Link to="/aeo" className="btn">GEO Dashboard</Link>
      </div>
      {banner && <Alert variant="success">{banner}</Alert>}
      {error && <Alert variant="error">{error}</Alert>}

      <Card title="Brand Profile">
        <form onSubmit={saveProfile}>
          <FormField id="aeo-brand" label="Brand Name" value={brandName} onChange={setBrandName} required />
          <FormField id="aeo-desc" label="Description" type="textarea" rows={2} value={description} onChange={setDescription} />
          <FormField id="aeo-aliases" label="Aliases (comma-separated)" value={aliases} onChange={setAliases} />
          <FormField id="aeo-domains" label="Owned Domains (comma-separated)" value={domains} onChange={setDomains} placeholder="halvenmark.example" />
          <FormField id="aeo-comps" label="Competitors (comma-separated)" value={competitors} onChange={setCompetitors} />
          <Button type="submit" variant="primary">Save Brand Profile</Button>
        </form>
      </Card>

      {can('settings.edit') && (
        <Card title="AI Engine Providers (Encrypted via GoCake SecretBox)">
          <DataTable<AEOProvider>
            rows={providers}
            getRowKey={(p) => p.engine}
            getRowTestId={(p) => `aeo-provider-${p.engine}`}
            emptyText="No providers configured."
            columns={[
              { key: 'engine', label: 'Engine', render: (p) => <span style={{ textTransform: 'capitalize', fontWeight: 600 }}>{p.engine}</span> },
              { key: 'is_configured', label: 'Status', render: (p) => <Badge variant={p.is_configured ? 'success' : 'default'}>{p.is_configured ? 'Key Configured' : 'Not Set'}</Badge> },
              {
                key: 'key',
                label: 'Set / Rotate API Key',
                render: (p) => (
                  <div className="row" style={{ flexWrap: 'nowrap' }}>
                    <input
                      type="password"
                      aria-label={`${p.engine} API key`}
                      placeholder="sk-..."
                      value={keyDrafts[p.engine] ?? ''}
                      onChange={(e) => setKeyDrafts((d) => ({ ...d, [p.engine]: e.target.value }))}
                    />
                    <Button size="sm" variant="primary" onClick={() => void saveProvider(p.engine)}>Save Key</Button>
                  </div>
                ),
              },
            ]}
          />
        </Card>
      )}
    </div>
  );
};

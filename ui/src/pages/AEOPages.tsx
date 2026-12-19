import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api/client';
import { useAuth } from '../auth/AuthContext';
import { ScaffoldResource } from '../components/ScaffoldResource';
import { Alert, Badge, Button, Card, DataTable, FormField, KPICard, Modal } from '../components/ui';
import type { BadgeVariant } from '../components/ui';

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
  failed_answers: number;
  brand_mentions: number;
  visibility_pct: number;
}

interface AEOCitationStat {
  domain: string;
  citations: number;
  with_brand_mention: number;
  is_owned_brand_domain: boolean;
}

type AEORunStatus = 'queued' | 'running' | 'completed' | 'partial' | 'failed';

interface AEORun {
  id: number;
  status: AEORunStatus;
  total_queries: number;
  completed_queries: number;
  failed_queries: number;
  error: string;
  created_at: string;
  completed_at?: string;
}

interface AEODashboardData {
  profile: AEOProfile | null;
  active_prompts: number;
  configured_providers: number;
  total_answers: number;
  failed_answers: number;
  brand_mentions: number;
  visibility_pct: number;
  engines: AEOEngineStat[];
  share_of_voice: Record<string, number>;
  citations: AEOCitationStat[];
  recent_runs: AEORun[];
}

const RUN_STATUS_VARIANT: Record<AEORunStatus, BadgeVariant> = {
  queued: 'default',
  running: 'primary',
  completed: 'success',
  partial: 'warning',
  failed: 'danger',
};

const RUN_POLL_MS = 1500;

/** One sentence describing how a finished run went. */
function describeRun(run: AEORun): string {
  const answered = run.completed_queries - run.failed_queries;
  if (run.status === 'completed') {
    return `Visibility run #${run.id} completed: ${answered} answers recorded.`;
  }
  const detail = run.error ? ` (${run.error})` : '';
  if (run.status === 'partial') {
    return `Visibility run #${run.id} finished with failures: ${answered} answers recorded, ${run.failed_queries} of ${run.total_queries} engine calls failed${detail}.`;
  }
  return `Visibility run #${run.id} failed: no answer was recorded${detail}.`;
}

/** What still has to be configured before a run can start. */
function missingSetup(data: AEODashboardData): string[] {
  const missing: string[] = [];
  if (!data.profile) missing.push('a brand profile');
  if (data.active_prompts === 0) missing.push('at least one active prompt');
  if (data.configured_providers === 0) missing.push('at least one answer engine provider');
  return missing;
}

export const AEODashboardPage: React.FC = () => {
  const { can } = useAuth();
  const [data, setData] = useState<AEODashboardData | null>(null);
  const [error, setError] = useState('');
  const [lastRun, setLastRun] = useState<AEORun | null>(null);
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
    setLastRun(null);
    try {
      let { run } = await api.post<{ run: AEORun }>('/aeo/runs');
      // A run executed in the background is still queued or running here:
      // follow it on the dashboard until it finishes.
      while (run.status === 'queued' || run.status === 'running') {
        await new Promise((resolve) => setTimeout(resolve, RUN_POLL_MS));
        const fresh = await api.get<AEODashboardData>('/aeo/dashboard');
        setData(fresh);
        const current = fresh.recent_runs.find((r) => r.id === run.id);
        if (!current) break;
        run = current;
      }
      setLastRun(run);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Run failed');
    } finally {
      setRunning(false);
    }
  };

  if (!data && !error) return <div className="muted">Loading GEO / AEO visibility...</div>;

  const missing = data ? missingSetup(data) : [];

  return (
    <div>
      <div className="space-between" style={{ marginBottom: 16 }}>
        <h1>GEO / Answer-Engine Visibility</h1>
        <div className="row">
          {can('aeo_prompts.index') && <Link to="/aeo/prompts" className="btn">Prompts</Link>}
          <Link to="/aeo/citations" className="btn">Citations</Link>
          <Link to="/aeo/settings" className="btn">Brand &amp; Providers</Link>
          {can('aeo.manage') && (
            <Button
              variant="primary"
              disabled={running || missing.length > 0}
              onClick={() => void startRun()}
              data-testid="aeo-run-btn"
            >
              {running ? 'Asking the engines...' : 'Run Visibility Check'}
            </Button>
          )}
        </div>
      </div>

      {lastRun && (
        <Alert variant={lastRun.status === 'completed' ? 'success' : 'error'} data-testid="aeo-run-result">
          {describeRun(lastRun)}
        </Alert>
      )}
      {error && <Alert variant="error">{error}</Alert>}

      {data && missing.length > 0 && (
        <Card title="Finish setup before running a visibility check" data-testid="aeo-setup-card" style={{ marginBottom: 16 }}>
          <div className="muted" style={{ marginBottom: 10 }}>
            A run asks every active prompt on every configured answer engine. Still missing: {missing.join(', ')}.
          </div>
          <div className="row">
            <Link to="/aeo/settings" className="btn">Configure brand &amp; providers</Link>
            {can('aeo_prompts.index') && <Link to="/aeo/prompts" className="btn">Manage prompts</Link>}
          </div>
        </Card>
      )}

      {data && (
        <>
          <div className="grid grid-4" style={{ marginBottom: 16 }}>
            <KPICard label="Tracked Brand" value={data.profile?.brand_name || 'Not configured'} compactValue testId="aeo-brand-kpi" />
            <KPICard label="Overall Visibility" value={`${Math.round(data.visibility_pct)}%`} testId="aeo-visibility-kpi" />
            <KPICard label="Brand Mentions" value={`${data.brand_mentions} / ${data.total_answers}`} testId="aeo-mentions-kpi" />
            <KPICard label="Failed Engine Calls" value={data.failed_answers} testId="aeo-failed-kpi" />
          </div>

          <div className="grid grid-4" style={{ marginBottom: 16 }}>
            <Card title="Visibility by Answer Engine" style={{ gridColumn: 'span 2' }}>
              <DataTable<AEOEngineStat>
                rows={data.engines ?? []}
                getRowKey={(e) => e.engine}
                getRowTestId={(e) => `aeo-engine-${e.engine}`}
                emptyText="No answers recorded yet. Configure your brand profile, prompts and a provider, then start a run."
                columns={[
                  { key: 'engine', label: 'Engine', render: (e) => <span style={{ textTransform: 'capitalize', fontWeight: 600 }}>{e.engine}</span> },
                  { key: 'brand_mentions', label: 'Mentions' },
                  { key: 'total_answers', label: 'Answers' },
                  { key: 'failed_answers', label: 'Failed', render: (e) => (e.failed_answers > 0 ? <Badge variant="danger">{e.failed_answers}</Badge> : 0) },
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

          <Card title="Recent Runs">
            <DataTable<AEORun>
              rows={data.recent_runs ?? []}
              getRowKey={(r) => r.id}
              getRowTestId={(r) => `aeo-run-${r.id}`}
              emptyText="No runs yet."
              columns={[
                { key: 'id', label: 'Run', render: (r) => `#${r.id}` },
                { key: 'status', label: 'Status', render: (r) => <Badge variant={RUN_STATUS_VARIANT[r.status] ?? 'default'}>{r.status}</Badge> },
                { key: 'answers', label: 'Answers', render: (r) => `${r.completed_queries - r.failed_queries} / ${r.total_queries}` },
                { key: 'failed_queries', label: 'Failed' },
                { key: 'created_at', label: 'Started', render: (r) => new Date(r.created_at).toLocaleString() },
                { key: 'error', label: 'Note', render: (r) => r.error || '' },
              ]}
            />
          </Card>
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
  run_id: number;
  engine: string;
  model: string;
  answer_text: string;
  error: string;
  brand_mentioned: boolean;
  mention_position: number;
  citations_json: string;
}

function parseStringList(raw?: string): string[] {
  if (!raw) return [];
  try {
    const arr: unknown = JSON.parse(raw);
    return Array.isArray(arr) ? arr.filter((v): v is string => typeof v === 'string') : [];
  } catch {
    return [];
  }
}

const AnswerCard: React.FC<{ answer: AEOAnswer }> = ({ answer }) => {
  const citations = parseStringList(answer.citations_json);
  return (
    <Card style={{ padding: 12, marginBottom: 8 }} data-testid={`aeo-answer-${answer.engine}`}>
      <div className="space-between" style={{ marginBottom: 6 }}>
        <span>
          <strong style={{ textTransform: 'capitalize' }}>{answer.engine}</strong>{' '}
          <span className="muted">{answer.model} · run #{answer.run_id}</span>
        </span>
        {answer.error ? (
          <Badge variant="danger">Failed</Badge>
        ) : (
          <Badge variant={answer.brand_mentioned ? 'success' : 'default'}>
            {answer.brand_mentioned ? `Mentioned (at character ${answer.mention_position + 1})` : 'Not Mentioned'}
          </Badge>
        )}
      </div>
      {answer.error ? (
        <Alert variant="error" role="note" style={{ marginBottom: 0 }}>{answer.error}</Alert>
      ) : (
        <div style={{ fontSize: 13, whiteSpace: 'pre-wrap' }}>{answer.answer_text || <span className="muted">The engine returned an empty answer.</span>}</div>
      )}
      {citations.length > 0 && (
        <div className="muted" style={{ marginTop: 6 }}>
          Sources: {citations.join(', ')}
        </div>
      )}
    </Card>
  );
};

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
            ansModal.answers.map((a) => <AnswerCard key={a.id} answer={a} />)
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
  is_configured: boolean;
  has_api_key: boolean;
  model: string;
  default_model: string;
  model_override: string;
  base_url_override: string;
}

interface ProviderDraft {
  engine: string;
  defaultModel: string;
  hasAPIKey: boolean;
  apiKey: string;
  clearAPIKey: boolean;
  modelOverride: string;
  baseURLOverride: string;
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
  const [draft, setDraft] = useState<ProviderDraft | null>(null);
  const [draftError, setDraftError] = useState('');
  const [banner, setBanner] = useState('');
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    try {
      const pRes = await api.get<{ profile: AEOProfile | null }>('/aeo/profile');
      if (pRes.profile) {
        setBrandName(pRes.profile.brand_name);
        setDescription(pRes.profile.description);
        setAliases(parseStringList(pRes.profile.aliases_json).join(', '));
        setDomains(parseStringList(pRes.profile.domains_json).join(', '));
        setCompetitors(parseStringList(pRes.profile.competitors_json).join(', '));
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
    setBanner('');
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

  const editProvider = (p: AEOProvider) => {
    setDraftError('');
    setDraft({
      engine: p.engine,
      defaultModel: p.default_model,
      hasAPIKey: p.has_api_key,
      apiKey: '',
      clearAPIKey: false,
      modelOverride: p.model_override,
      baseURLOverride: p.base_url_override,
    });
  };

  const saveProvider = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!draft) return;
    setDraftError('');
    setBanner('');
    try {
      await api.put(`/aeo/providers/${draft.engine}`, {
        api_key: draft.clearAPIKey ? '' : draft.apiKey,
        clear_api_key: draft.clearAPIKey,
        model_override: draft.modelOverride.trim(),
        base_url_override: draft.baseURLOverride.trim(),
      });
      setBanner(`Provider settings saved for ${draft.engine}.`);
      setDraft(null);
      await load();
    } catch (err) {
      setDraftError(err instanceof Error ? err.message : 'Failed to save provider');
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
          <FormField id="aeo-aliases" label="Aliases (comma-separated)" value={aliases} onChange={setAliases} help="Other names answers may use for the brand; they count as brand mentions." />
          <FormField id="aeo-domains" label="Owned Domains (comma-separated)" value={domains} onChange={setDomains} placeholder="halvenmark.example" />
          <FormField id="aeo-comps" label="Competitors (comma-separated)" value={competitors} onChange={setCompetitors} />
          {can('aeo.manage') && <Button type="submit" variant="primary">Save Brand Profile</Button>}
        </form>
      </Card>

      {can('settings.edit') && (
        <Card title="Answer Engine Providers">
          <div className="muted" style={{ marginBottom: 10 }}>
            A visibility run asks only the configured engines. API keys are stored encrypted and never shown again.
          </div>
          <DataTable<AEOProvider>
            rows={providers}
            getRowKey={(p) => p.engine}
            getRowTestId={(p) => `aeo-provider-${p.engine}`}
            emptyText="No providers available."
            columns={[
              { key: 'engine', label: 'Engine', render: (p) => <span style={{ textTransform: 'capitalize', fontWeight: 600 }}>{p.engine}</span> },
              { key: 'is_configured', label: 'Status', render: (p) => <Badge variant={p.is_configured ? 'success' : 'default'}>{p.is_configured ? 'Configured' : 'Not Configured'}</Badge> },
              { key: 'has_api_key', label: 'API Key', render: (p) => (p.has_api_key ? 'Stored' : 'None') },
              { key: 'model', label: 'Model' },
              { key: 'base_url_override', label: 'Endpoint', render: (p) => p.base_url_override || <span className="muted">{p.engine === 'custom' ? 'Not set' : 'Official'}</span> },
            ]}
            renderActions={(p) => (
              <Button size="sm" onClick={() => editProvider(p)}>Configure</Button>
            )}
          />
        </Card>
      )}

      {draft && (
        <Modal title={`Configure ${draft.engine}`} ariaLabel="Configure Provider">
          <form onSubmit={saveProvider}>
            {draftError && <Alert variant="error">{draftError}</Alert>}
            <FormField
              id="aeo-provider-key"
              label="API Key"
              type="password"
              value={draft.apiKey}
              disabled={draft.clearAPIKey}
              onChange={(v) => setDraft({ ...draft, apiKey: v })}
              placeholder={draft.hasAPIKey ? 'Leave blank to keep the stored key' : 'sk-...'}
              help={draft.engine === 'custom' ? 'Optional: self-hosted servers often need no key.' : undefined}
            />
            {draft.hasAPIKey && (
              <FormField
                id="aeo-provider-clear-key"
                label="Remove the stored key"
                type="checkbox"
                inlineCheckbox
                checked={draft.clearAPIKey}
                onCheckedChange={(v) => setDraft({ ...draft, clearAPIKey: v })}
              />
            )}
            <FormField
              id="aeo-provider-model"
              label="Model Override"
              value={draft.modelOverride}
              onChange={(v) => setDraft({ ...draft, modelOverride: v })}
              placeholder={draft.defaultModel}
              help={`Leave blank to use ${draft.defaultModel}.`}
            />
            <FormField
              id="aeo-provider-base-url"
              label={draft.engine === 'custom' ? 'Base URL (OpenAI-compatible)' : 'Base URL Override'}
              value={draft.baseURLOverride}
              onChange={(v) => setDraft({ ...draft, baseURLOverride: v })}
              placeholder="https://..."
              help={draft.engine === 'custom' ? 'Required: the custom engine is configured by its endpoint.' : 'Leave blank to use the official endpoint.'}
            />
            <div className="row" style={{ justifyContent: 'flex-end', marginTop: 14 }}>
              <Button onClick={() => setDraft(null)}>Cancel</Button>
              <Button type="submit" variant="primary">Save Provider</Button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
};

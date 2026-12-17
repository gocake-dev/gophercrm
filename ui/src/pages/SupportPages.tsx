import React, { useEffect, useState } from 'react';
import { api } from '../api/client';
import { useAuth } from '../auth/AuthContext';
import { ScaffoldResource } from '../components/ScaffoldResource';
import { Badge, Button, Card, FormField, Modal } from '../components/ui';

interface Ticket {
  id: number;
  subject: string;
  description: string;
  status: string;
  priority: string;
  customer_id?: number;
}

interface TicketComment {
  id: number;
  body: string;
  is_internal: boolean;
  created_at: string;
}

export const TicketsPage: React.FC = () => {
  const { user } = useAuth();
  const [modal, setModal] = useState<{ ticket: Ticket; comments: TicketComment[] } | null>(null);
  const [body, setBody] = useState('');
  const [isInternal, setIsInternal] = useState(false);

  const openComments = async (tk: Ticket) => {
    const res = await api.get<{ comments: TicketComment[] }>(`/tickets/${tk.id}/comments`);
    setModal({ ticket: tk, comments: res.comments ?? [] });
  };

  const addComment = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!modal || !body.trim()) return;
    const text = body.trim();
    const internal = isInternal;
    setBody('');
    setIsInternal(false);
    await api.post(`/tickets/${modal.ticket.id}/comments`, { body: text, is_internal: internal });
    await openComments(modal.ticket);
  };

  return (
    <>
      <ScaffoldResource<Ticket>
        title="Tickets"
        singular="Ticket"
        endpoint="/tickets"
        listKey="tickets"
        permPrefix="tickets"
        filters={[
          { param: 'search', label: 'Subject', type: 'search' },
          { param: 'status', label: 'Status', type: 'select', options: ['open', 'in_progress', 'waiting', 'resolved', 'closed'].map((v) => ({ value: v, label: v })) },
          { param: 'priority', label: 'Priority', type: 'select', options: ['low', 'medium', 'high', 'urgent'].map((v) => ({ value: v, label: v })) },
        ]}
        columns={[
          { key: 'subject', label: 'Subject' },
          { key: 'status', label: 'Status', render: (t) => <Badge variant="primary">{t.status}</Badge> },
          { key: 'priority', label: 'Priority', render: (t) => <Badge variant={t.priority === 'urgent' || t.priority === 'high' ? 'danger' : 'default'}>{t.priority}</Badge> },
        ]}
        fields={[
          { name: 'subject', label: 'Subject', required: true },
          { name: 'description', label: 'Description', type: 'textarea' },
          { name: 'status', label: 'Status', type: 'select', defaultValue: 'open', options: ['open', 'in_progress', 'waiting', 'resolved', 'closed'].map((v) => ({ value: v, label: v })) },
          { name: 'priority', label: 'Priority', type: 'select', defaultValue: 'medium', options: ['low', 'medium', 'high', 'urgent'].map((v) => ({ value: v, label: v })) },
          { name: 'customer_id', label: 'Customer ID', type: 'number' },
        ]}
        rowActions={[{ label: 'Comments', testId: 'ticket-comments', onClick: (t) => openComments(t) }]}
      />

      {modal && (
        <Modal title={`Comments — ${modal.ticket.subject}`} ariaLabel="Ticket Comments">
          <div style={{ marginBottom: 14 }}>
            {modal.comments.length === 0 ? (
              <div className="muted">No comments yet.</div>
            ) : (
              modal.comments.map((cm) => (
                <Card key={cm.id} style={{ padding: 10, marginBottom: 8 }}>
                  <div className="space-between">
                    <strong>{cm.is_internal ? 'Internal Note' : 'Reply'}</strong>
                    <Badge variant={cm.is_internal ? 'warning' : 'success'}>{cm.is_internal ? 'Internal' : 'Public'}</Badge>
                  </div>
                  <div>{cm.body}</div>
                </Card>
              ))
            )}
          </div>
          <form onSubmit={addComment}>
            <FormField id="tk-comment-body" label="Add Comment" type="textarea" rows={2} value={body} onChange={setBody} required />
            {user?.role !== 'customer' && (
              <FormField
                id="tk-internal"
                label="Internal note (hidden from customer)"
                type="checkbox"
                inlineCheckbox
                checked={isInternal}
                onCheckedChange={setIsInternal}
              />
            )}
            <div className="row" style={{ justifyContent: 'flex-end' }}>
              <Button onClick={() => setModal(null)}>Close</Button>
              <Button type="submit" variant="primary">Post Comment</Button>
            </div>
          </form>
        </Modal>
      )}
    </>
  );
};

interface Label {
  id: number;
  name: string;
  color: string;
}

export const LabelsPage: React.FC = () => (
  <ScaffoldResource<Label>
    title="Labels"
    singular="Label"
    endpoint="/labels"
    listKey="labels"
    permPrefix="labels"
    filters={[{ param: 'search', label: 'Name', type: 'search' }]}
    columns={[
      {
        key: 'name',
        label: 'Label',
        render: (l) => (
          <Badge color={l.color}>{l.name}</Badge>
        ),
      },
      { key: 'color', label: 'Color' },
    ]}
    fields={[
      { name: 'name', label: 'Name', required: true },
      { name: 'color', label: 'Hex Color', defaultValue: '#3b82f6' },
    ]}
  />
);

interface Task {
  id: number;
  title: string;
  description: string;
  status: string;
  priority: string;
  due_date: string;
  customer_id?: number;
}

export const TasksPage: React.FC = () => {
  const [allLabels, setAllLabels] = useState<Label[]>([]);
  const [tagModal, setTagModal] = useState<{ task: Task; selected: number[] } | null>(null);

  useEffect(() => {
    api.get<{ labels: Label[] }>('/labels').then((res) => setAllLabels(res.labels ?? [])).catch(() => {});
  }, []);

  const openLabels = async (task: Task) => {
    const res = await api.get<{ labels: Label[] }>(`/tasks/${task.id}/labels`);
    setTagModal({ task, selected: (res.labels ?? []).map((l) => l.id) });
  };

  const saveLabels = async () => {
    if (!tagModal) return;
    await api.put(`/tasks/${tagModal.task.id}/labels`, { label_ids: tagModal.selected });
    setTagModal(null);
  };

  return (
    <>
      <ScaffoldResource<Task>
        title="Tasks"
        singular="Task"
        endpoint="/tasks"
        listKey="tasks"
        permPrefix="tasks"
        filters={[
          { param: 'search', label: 'Title', type: 'search' },
          { param: 'status', label: 'Status', type: 'select', options: ['pending', 'in_progress', 'completed', 'cancelled'].map((v) => ({ value: v, label: v })) },
          { param: 'priority', label: 'Priority', type: 'select', options: ['low', 'medium', 'high'].map((v) => ({ value: v, label: v })) },
          ...(allLabels.length > 0 ? [{ param: 'label_id', label: 'Label', type: 'select' as const, options: allLabels.map((l) => ({ value: String(l.id), label: l.name })) }] : []),
        ]}
        columns={[
          { key: 'title', label: 'Title' },
          { key: 'status', label: 'Status', render: (t) => <Badge variant={t.status === 'completed' ? 'success' : 'primary'}>{t.status}</Badge> },
          { key: 'priority', label: 'Priority' },
          { key: 'due_date', label: 'Due Date' },
        ]}
        fields={[
          { name: 'title', label: 'Title', required: true },
          { name: 'description', label: 'Description', type: 'textarea' },
          { name: 'status', label: 'Status', type: 'select', defaultValue: 'pending', options: ['pending', 'in_progress', 'completed', 'cancelled'].map((v) => ({ value: v, label: v })) },
          { name: 'priority', label: 'Priority', type: 'select', defaultValue: 'medium', options: ['low', 'medium', 'high'].map((v) => ({ value: v, label: v })) },
          { name: 'due_date', label: 'Due Date', placeholder: '2026-12-31' },
          { name: 'customer_id', label: 'Customer ID', type: 'number' },
        ]}
        rowActions={[
          {
            label: 'Complete',
            testId: 'complete-task',
            perm: 'tasks.edit',
            variant: 'primary',
            visible: (t) => t.status !== 'completed',
            onClick: async (t, reload, setBanner) => {
              await api.post(`/tasks/${t.id}/complete`);
              setBanner(`Task "${t.title}" completed.`);
              await reload();
            },
          },
          { label: 'Labels', testId: 'task-labels', perm: 'tasks.edit', onClick: (t) => openLabels(t) },
        ]}
      />

      {tagModal && (
        <Modal
          title={`Labels — ${tagModal.task.title}`}
          ariaLabel="Assign Task Labels"
          footer={(
            <>
              <Button onClick={() => setTagModal(null)}>Cancel</Button>
              <Button variant="primary" onClick={() => void saveLabels()}>Save Labels</Button>
            </>
          )}
        >
          {allLabels.length === 0 ? (
            <div className="muted">Create labels first on the Labels page.</div>
          ) : (
            allLabels.map((l) => (
              <label key={l.id} className="row" style={{ marginBottom: 8 }}>
                <input
                  type="checkbox"
                  checked={tagModal.selected.includes(l.id)}
                  onChange={(e) => {
                    const next = e.target.checked
                      ? [...tagModal.selected, l.id]
                      : tagModal.selected.filter((id) => id !== l.id);
                    setTagModal({ ...tagModal, selected: next });
                  }}
                />
                <Badge color={l.color}>{l.name}</Badge>
              </label>
            ))
          )}
        </Modal>
      )}
    </>
  );
};

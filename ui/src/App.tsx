import React from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AuthProvider, useAuth } from './auth/AuthContext';
import { Layout } from './components/Layout';
import { LoginPage, RegisterPage } from './pages/AuthPages';
import { DashboardPage } from './pages/DashboardPage';
import { CompaniesPage, CustomersPage, DealsPage, LeadsPage, PipelineBoardPage } from './pages/SalesPages';
import { ProductsPage, PublicQuotePage, QuotesPage } from './pages/CommercePages';
import { LabelsPage, TasksPage, TicketsPage } from './pages/SupportPages';
import { APIKeysPage, AuditLogsPage, NotificationsPage, RolesPage, SettingsPage, UsersPage, WebhooksPage } from './pages/AdminPages';
import { AutomationsPage, FormsPage, PublicFormConfirmPage, PublicFormPage } from './pages/AutomationPages';
import { AEOCitationsPage, AEODashboardPage, AEOPromptsPage, AEOSettingsPage } from './pages/AEOPages';

const Protected: React.FC<{ perm?: string; children: React.ReactNode }> = ({ perm, children }) => {
  const { user, loading, can } = useAuth();
  if (loading) return <div className="auth-page muted">Loading session...</div>;
  if (!user) return <Navigate to="/login" replace />;
  if (perm && !can(perm)) return <div className="card alert alert-error">You do not have permission to view this page.</div>;
  return <>{children}</>;
};

export const App: React.FC = () => (
  <AuthProvider>
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/register" element={<RegisterPage />} />
        <Route path="/public/quotes/:token" element={<PublicQuotePage />} />
        <Route path="/public/forms/confirm/:token" element={<PublicFormConfirmPage />} />
        <Route path="/public/forms/:slug" element={<PublicFormPage />} />

        <Route path="/" element={<Protected><Layout /></Protected>}>
          <Route index element={<Protected perm="dashboard.view"><DashboardPage /></Protected>} />
          <Route path="leads" element={<Protected perm="leads.index"><LeadsPage /></Protected>} />
          <Route path="customers" element={<Protected perm="customers.index"><CustomersPage /></Protected>} />
          <Route path="companies" element={<Protected perm="companies.index"><CompaniesPage /></Protected>} />
          <Route path="deals" element={<Protected perm="deals.index"><DealsPage /></Protected>} />
          <Route path="deals/pipeline" element={<Protected perm="deals.index"><PipelineBoardPage /></Protected>} />
          <Route path="products" element={<Protected perm="products.index"><ProductsPage /></Protected>} />
          <Route path="quotes" element={<Protected perm="quotes.index"><QuotesPage /></Protected>} />
          <Route path="tickets" element={<Protected perm="tickets.index"><TicketsPage /></Protected>} />
          <Route path="tasks" element={<Protected perm="tasks.index"><TasksPage /></Protected>} />
          <Route path="labels" element={<Protected perm="labels.index"><LabelsPage /></Protected>} />
          <Route path="forms" element={<Protected perm="forms.index"><FormsPage /></Protected>} />
          <Route path="automations" element={<Protected perm="automations.index"><AutomationsPage /></Protected>} />
          <Route path="users" element={<Protected perm="users.index"><UsersPage /></Protected>} />
          <Route path="roles" element={<Protected perm="roles.index"><RolesPage /></Protected>} />
          <Route path="audit-logs" element={<Protected perm="audit.index"><AuditLogsPage /></Protected>} />
          <Route path="webhooks" element={<Protected perm="webhooks.index"><WebhooksPage /></Protected>} />
          <Route path="settings" element={<Protected perm="settings.index"><SettingsPage /></Protected>} />
          <Route path="api-keys" element={<Protected perm="apikeys.manage"><APIKeysPage /></Protected>} />
          <Route path="notifications" element={<Protected perm="notifications.index"><NotificationsPage /></Protected>} />
          <Route path="aeo" element={<Protected perm="aeo.view"><AEODashboardPage /></Protected>} />
          <Route path="aeo/prompts" element={<Protected perm="aeo_prompts.index"><AEOPromptsPage /></Protected>} />
          <Route path="aeo/citations" element={<Protected perm="aeo.view"><AEOCitationsPage /></Protected>} />
          <Route path="aeo/settings" element={<Protected perm="aeo.view"><AEOSettingsPage /></Protected>} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  </AuthProvider>
);

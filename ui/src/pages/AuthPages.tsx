import React, { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';
import { Alert, Button, Card, FormField } from '../components/ui';

export const LoginPage: React.FC = () => {
  const { login } = useAuth();
  const navigate = useNavigate();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [remember, setRemember] = useState(false);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (!email.trim() || !password) {
      setError('Email and password are required');
      return;
    }
    setLoading(true);
    try {
      await login(email.trim(), password, remember);
      navigate('/');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Sign in failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="auth-page">
      <Card className="auth-card">
        <h1>Sign in to GopherCRM</h1>
        <p className="muted" style={{ marginBottom: 16 }}>Enter your credentials to access your CRM workspace.</p>
        {error && <Alert variant="error">{error}</Alert>}
        <form onSubmit={onSubmit} noValidate>
          <FormField id="login-email" label="Email" type="email" value={email} onChange={setEmail} required />
          <FormField
            id="login-password"
            label="Password"
            type="password"
            value={password}
            onChange={setPassword}
            showPasswordToggle
            required
          />
          <FormField
            id="login-remember"
            label="Remember me"
            type="checkbox"
            inlineCheckbox
            checked={remember}
            onCheckedChange={setRemember}
          />
          <Button type="submit" variant="primary" fullWidth disabled={loading}>
            {loading ? 'Signing in...' : 'Sign In'}
          </Button>
        </form>
        <p className="muted" style={{ marginTop: 14, textAlign: 'center' }}>
          Need an account? <Link to="/register">Create one</Link>
        </p>
      </Card>
    </div>
  );
};

export const RegisterPage: React.FC = () => {
  const { register } = useAuth();
  const navigate = useNavigate();
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (!name.trim() || !email.trim()) {
      setError('Name and email are required');
      return;
    }
    if (!email.includes('@')) {
      setError('Please enter a valid email address');
      return;
    }
    if (password.length < 8) {
      setError('Password must be at least 8 characters');
      return;
    }
    setLoading(true);
    try {
      await register(name.trim(), email.trim(), password);
      navigate('/');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Registration failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="auth-page">
      <Card className="auth-card">
        <h1>Create Account</h1>
        <p className="muted" style={{ marginBottom: 16 }}>Self-registration is available only when the administrator has enabled it; new accounts never get administrator rights.</p>
        {error && <Alert variant="error">{error}</Alert>}
        <form onSubmit={onSubmit} noValidate>
          <FormField id="reg-name" label="Name" type="text" value={name} onChange={setName} required />
          <FormField id="reg-email" label="Email" type="email" value={email} onChange={setEmail} required />
          <FormField
            id="reg-password"
            label="Password"
            type="password"
            value={password}
            onChange={setPassword}
            showPasswordToggle
            required
          />
          <Button type="submit" variant="primary" fullWidth disabled={loading}>
            {loading ? 'Creating...' : 'Create Account'}
          </Button>
        </form>
        <p className="muted" style={{ marginTop: 14, textAlign: 'center' }}>
          Already registered? <Link to="/login">Sign in</Link>
        </p>
      </Card>
    </div>
  );
};

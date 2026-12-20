import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { api, clearSession, readSession, User, writeSession } from '../api/client';

export interface AuthContextValue {
  user: User | null;
  permissions: Record<string, string>;
  loading: boolean;
  can: (permKey: string) => boolean;
  login: (email: string, password: string, remember?: boolean) => Promise<void>;
  register: (name: string, email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  refreshMe: () => Promise<void>;
}

export const AuthContext = createContext<AuthContextValue | null>(null);

export function matchPermission(perms: Record<string, string>, key: string): boolean {
  if (!perms || !key) return false;
  if (perms[key]) return true;
  const dot = key.indexOf('.');
  if (dot > 0 && perms[`${key.slice(0, dot)}.*`]) return true;
  if (perms['*']) return true;
  return false;
}

export const AuthProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [user, setUser] = useState<User | null>(() => readSession()?.user ?? null);
  const [permissions, setPermissions] = useState<Record<string, string>>({});
  const [loading, setLoading] = useState<boolean>(() => Boolean(readSession()));

  const refreshMe = useCallback(async () => {
    const sess = readSession();
    if (!sess) {
      setUser(null);
      setPermissions({});
      setLoading(false);
      return;
    }
    try {
      const res = await api.get<{ user: User; permissions?: Record<string, string> }>('/auth/me');
      setUser(res.user);
      setPermissions(res.permissions ?? {});
    } catch {
      clearSession();
      setUser(null);
      setPermissions({});
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refreshMe();
  }, [refreshMe]);

  const login = useCallback(async (email: string, password: string, remember = false) => {
    const res = await api.post<{ user: User; access_token: string; refresh_token: string }>(
      '/auth/login',
      { email, password },
      { auth: false },
    );
    writeSession({
      accessToken: res.access_token,
      refreshToken: res.refresh_token,
      user: res.user,
      remember,
    });
    setUser(res.user);
    await refreshMe();
  }, [refreshMe]);

  const register = useCallback(async (name: string, email: string, password: string) => {
    const res = await api.post<{ user: User; access_token: string; refresh_token: string }>(
      '/auth/register',
      { name, email, password },
      { auth: false },
    );
    writeSession({
      accessToken: res.access_token,
      refreshToken: res.refresh_token,
      user: res.user,
      remember: false,
    });
    setUser(res.user);
    await refreshMe();
  }, [refreshMe]);

  const logout = useCallback(async () => {
    try {
      await api.post('/auth/logout');
    } catch {
      // Clear local session regardless of transport error.
    } finally {
      clearSession();
      setUser(null);
      setPermissions({});
    }
  }, []);

  const can = useCallback((permKey: string) => matchPermission(permissions, permKey), [permissions]);

  return (
    <AuthContext.Provider value={{ user, permissions, loading, can, login, register, logout, refreshMe }}>
      {children}
    </AuthContext.Provider>
  );
};

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used inside AuthProvider');
  return ctx;
}

import { create } from 'zustand';

interface AuthState {
  isAuthenticated: boolean;
  isLoading: boolean;
  checkAuth: () => Promise<void>;
  verify: (password: string, remember: boolean) => Promise<boolean>;
  logout: () => Promise<void>;
}

export const useAuthStore = create<AuthState>((set) => ({
  isAuthenticated: false,
  isLoading: true,

  checkAuth: async () => {
    try {
      const res = await fetch('/api/auth/check', { credentials: 'same-origin' });
      if (!res.ok) throw new Error('Failed to check auth');
      const data = await res.json();
      set({ isAuthenticated: Boolean(data.authenticated), isLoading: false });
    } catch {
      set({ isAuthenticated: false, isLoading: false });
    }
  },

  verify: async (password: string, remember: boolean) => {
    try {
      const res = await fetch('/api/auth/verify', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ password, remember }),
      });
      if (!res.ok) throw new Error('Failed to verify');
      const data = await res.json();

      if (data.success) {
        set({ isAuthenticated: true });
        return true;
      }
      return false;
    } catch {
      return false;
    }
  },

  logout: async () => {
    try {
      await fetch('/api/auth/logout', {
        method: 'POST',
        credentials: 'same-origin',
      });
    } catch {
      // Ignore network errors; the user is still signed out locally
    }
    set({ isAuthenticated: false });
  },
}));

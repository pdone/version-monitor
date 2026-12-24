export class ApiError extends Error {
  status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

export async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  if (options.body !== undefined && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const res = await fetch(`/api${path}`, { ...options, headers });

  if (!res.ok) {
    let message = `Request failed with status ${res.status}`;
    try {
      const data = await res.json();
      if (data && typeof data.error === 'string') {
        message = data.error;
      }
    } catch {
      // Ignore non-JSON error bodies
    }
    throw new ApiError(message, res.status);
  }

  if (res.status === 204) {
    return undefined as T;
  }

  const text = await res.text();
  return text ? (JSON.parse(text) as T) : (undefined as T);
}

export interface Repository {
  id: number;
  owner: string;
  repo: string;
  description: string | null;
  htmlUrl: string | null;
  isActive: boolean;
  useGlobalCron: boolean;
  cronExpression: string;
  localVersion: string | null;
  latestVersion: string | null;
  latestVersionUrl: string | null;
  hasUpdate: boolean;
  lastCheckedAt: string | null;
  latestReleasePublishedAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export const repoApi = {
  getAll: () => request<Repository[]>('/repos'),
  getById: (id: number) => request<Repository>(`/repos/${id}`),
  create: (data: { owner: string; repo: string; useGlobalCron?: boolean; cronExpression?: string }) =>
    request<Repository>('/repos', { method: 'POST', body: JSON.stringify(data) }),
  update: (id: number, data: Partial<Repository>) =>
    request<Repository>(`/repos/${id}`, { method: 'PUT', body: JSON.stringify(data) }),
  delete: (id: number) => request<void>(`/repos/${id}`, { method: 'DELETE' }),
  markUpdated: (id: number) =>
    request<Repository>(`/repos/${id}/mark-updated`, { method: 'POST' }),
  triggerCheck: (id: number) =>
    request<Repository>(`/repos/${id}/check`, { method: 'POST' }),
};

export const settingsApi = {
  get: () => request<Record<string, string>>('/settings'),
  getDefaults: () => request<Record<string, string>>('/settings/defaults'),
  update: (data: Record<string, string>) =>
    request<Record<string, string>>('/settings', { method: 'PUT', body: JSON.stringify(data) }),
  testNotification: (channel?: string, templates?: Record<string, string>) =>
    request<{ message: string; errors?: string[] }>('/settings/test-notification', {
      method: 'POST',
      body: JSON.stringify({ channel, templates }),
    }),
};

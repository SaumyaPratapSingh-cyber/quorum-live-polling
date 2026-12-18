const API_BASE = (import.meta.env.VITE_API_URL || '').replace(/\/+$/, '');

const AUTH_TOKEN_KEY = 'quorum_auth_token';
const VOTER_TOKEN_KEY = 'quorum_voter_token';

export function getAuthToken() {
  try {
    return localStorage.getItem(AUTH_TOKEN_KEY) || '';
  } catch {
    return '';
  }
}

export function setAuthToken(token) {
  try {
    if (token) {
      localStorage.setItem(AUTH_TOKEN_KEY, token);
    } else {
      localStorage.removeItem(AUTH_TOKEN_KEY);
    }
  } catch {
    // Ignore storage quota errors in restricted browsing modes.
  }
}

export function getVoterToken() {
  try {
    return localStorage.getItem(VOTER_TOKEN_KEY) || '';
  } catch {
    return '';
  }
}

export function setVoterToken(token) {
  try {
    if (token) {
      localStorage.setItem(VOTER_TOKEN_KEY, token);
    }
  } catch {
    // Ignore storage errors.
  }
}

export function buildApiUrl(path) {
  return `${API_BASE}${path}`;
}

export async function apiRequest(path, options = {}) {
  const { method = 'GET', body, headers = {}, signal } = options;
  const authToken = getAuthToken();
  const voterToken = getVoterToken();

  const finalHeaders = {
    ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
    ...(authToken ? { Authorization: `Bearer ${authToken}` } : {}),
    ...(voterToken ? { 'X-Voter-Token': voterToken } : {}),
    ...headers,
  };

  const res = await fetch(buildApiUrl(path), {
    method,
    headers: finalHeaders,
    credentials: 'include',
    body: body !== undefined ? JSON.stringify(body) : undefined,
    signal,
  });

  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || `Request failed (${res.status})`);
    err.status = res.status;
    throw err;
  }
  return data;
}

export const authApi = {
  register: (payload) => apiRequest('/api/auth/register', { method: 'POST', body: payload }),
  login: (payload) => apiRequest('/api/auth/login', { method: 'POST', body: payload }),
  logout: () => apiRequest('/api/auth/logout', { method: 'POST' }),
  me: () => apiRequest('/api/auth/me'),
};

export const pollsApi = {
  listMine: () => apiRequest('/api/my-polls'),
  create: (payload) => apiRequest('/api/polls', { method: 'POST', body: payload }),
  getByCode: async (code) => {
    const data = await apiRequest(`/api/polls/${encodeURIComponent(code)}`);
    if (data.poll?.voterToken) {
      setVoterToken(data.poll.voterToken);
    }
    return data;
  },
  vote: (code, optionId) =>
    apiRequest(`/api/polls/${encodeURIComponent(code)}/vote`, {
      method: 'POST',
      body: { optionId },
    }),
  updateControls: (code, payload) =>
    apiRequest(`/api/polls/${encodeURIComponent(code)}/controls`, {
      method: 'PATCH',
      body: payload,
    }),
  remove: (code) =>
    apiRequest(`/api/polls/${encodeURIComponent(code)}`, {
      method: 'DELETE',
    }),
};

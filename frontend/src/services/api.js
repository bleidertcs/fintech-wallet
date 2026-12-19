import axios from 'axios';

const api = axios.create({
  baseURL: import.meta.env.VITE_API_URL || '/api',
  timeout: 15000,
});

function generateCorrelationId() {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `web-${Date.now()}-${Math.random().toString(16).slice(2, 10)}`;
}

api.interceptors.request.use((config) => {
  const token = localStorage.getItem('token');
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  if (!config.headers['X-Correlation-Id']) {
    config.headers['X-Correlation-Id'] = generateCorrelationId();
  }
  return config;
});

let refreshPromise = null;

api.interceptors.response.use(
  (response) => response,
  async (error) => {
    const originalRequest = error.config;
    const isAuthRoute = originalRequest?.url?.includes('/auth/');
    const isRegisterPage = typeof window !== 'undefined' && window.location?.pathname === '/register';
    const isLoginPage = typeof window !== 'undefined' && window.location?.pathname === '/login';

    if (
      error.response?.status === 401 &&
      !originalRequest?._retry &&
      !isAuthRoute &&
      !isRegisterPage &&
      !isLoginPage &&
      !originalRequest?.skipAuthRedirect
    ) {
      const storedRefreshToken = localStorage.getItem('refreshToken');
      if (storedRefreshToken) {
        originalRequest._retry = true;
        try {
          if (!refreshPromise) {
            refreshPromise = axios
              .post(`${api.defaults.baseURL}/auth/refresh`, { refreshToken: storedRefreshToken })
              .finally(() => {
                refreshPromise = null;
              });
          }
          const refreshRes = await refreshPromise;
          const { token, refreshToken, sessionId } = refreshRes.data || {};
          if (token) {
            localStorage.setItem('token', token);
            if (refreshToken) localStorage.setItem('refreshToken', refreshToken);
            if (sessionId) localStorage.setItem('sessionId', sessionId);
            originalRequest.headers.Authorization = `Bearer ${token}`;
            return api(originalRequest);
          }
        } catch {
          // Refresh failed; fall through to logout cleanup
        }
      }

      localStorage.removeItem('token');
      localStorage.removeItem('refreshToken');
      localStorage.removeItem('sessionId');
      localStorage.removeItem('user');
      window.location.href = '/login';
    }
    return Promise.reject(error);
  }
);

export const authService = {
  register: (email, password, name) => api.post('/auth/register', { email, password, name }),
  login: (email, password) => api.post('/auth/login', { email, password }),
  verifyTotp: (email, code) => api.post('/auth/verify-totp', { email, code }),
  refreshToken: (refreshToken) => api.post('/auth/refresh', { refreshToken }),
  logout: (sessionId) => api.post('/auth/logout', { sessionId }),
  getSessions: () => api.get('/auth/sessions'),
  revokeSession: (sessionId) => api.delete(`/auth/sessions/${sessionId}`),
  verifyEmail: (token) => api.get(`/auth/verify-email?token=${token}`),
  setupTotp: (email) => api.post('/auth/setup-totp', { email }),
  enableTotp: (email, code) => api.post('/auth/enable-totp', { email, code }),
  disableTotp: (email) => api.post('/auth/disable-totp', { email }),
  getMe: (email) => api.get(`/auth/me?email=${email}`),
  resendVerification: (email) => api.post('/auth/resend-verification', { email }),
  changePassword: (data) => api.put('/auth/change-password', data),
  promoteAdmin: (email) => api.put('/auth/promote-admin', { email }),
};

export const userService = {
  create: (data) => api.post('/users', data),
  getAll: () => api.get('/users'),
  getProfileByEmail: (email) => api.get(`/users/profile/by-email/${email}`),
  getById: (id) => api.get(`/users/profile/${id}`),
  updateBalance: (id, amount) => api.put(`/users/profile/${id}/balance`, { amount }),
  updateSettings: (id, params) => api.put(`/users/profile/${id}/settings`, params),
};

export const transactionService = {
  transfer: (data) => api.post('/transactions/transfer', data),
  getByUser: (userId) => api.get(`/transactions/user/${userId}`),
  getAll: () => api.get('/transactions/all'),
  createQrIntent: (data) => api.post('/transactions/qr-intent', data),
  getQrIntent: (intentId) => api.get(`/transactions/qr-intent/${intentId}`),
  // Money requests
  createRequest: (data) => api.post('/transactions/request', data),
  getRequests: (userId) => api.get(`/transactions/requests/${userId}`),
  acceptRequest: (id) => api.put(`/transactions/requests/${id}/accept`),
  rejectRequest: (id) => api.put(`/transactions/requests/${id}/reject`),
};

export const workerService = {
  downloadReceiptPdf: (transactionId, params) =>
    api.get(`/worker/receipts/${transactionId}/pdf`, {
      params,
      responseType: 'blob',
    }),
};

export const notificationService = {
  getByUser: (userId) => api.get(`/notifications/${userId}`),
  markAsRead: (id) => api.put(`/notifications/${id}/read`),
  getUnreadCount: (userId) => api.get(`/notifications/${userId}/unread-count`),
};

// Currency utils
export const CURRENCIES = {
  VES: { symbol: 'Bs.', name: 'Bolívar Venezolano', flag: 'VE' },
  USD: { symbol: 'US$', name: 'Dólar', flag: 'US' },
  EUR: { symbol: '€', name: 'Euro', flag: 'EU' },
};

export const EXCHANGE_RATES = {
  VES: { VES: 1, USD: 0.025, EUR: 0.023 },
  USD: { VES: 40, USD: 1, EUR: 0.91 },
  EUR: { VES: 44, USD: 1.10, EUR: 1 },
};

export const convertCurrency = (amount, from, to) => {
  const rate = EXCHANGE_RATES[from]?.[to] || 1;
  return amount * rate;
};

export default api;

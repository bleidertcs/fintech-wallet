import { createContext, useContext, useState } from 'react';
import { authService, userService } from '../services/api';

const AuthContext = createContext(null);

function readStoredUser() {
  try {
    const token = localStorage.getItem('token');
    const savedUser = localStorage.getItem('user');
    if (!token || !savedUser) return null;
    return JSON.parse(savedUser);
  } catch {
    localStorage.removeItem('user');
    return null;
  }
}

function saveSessionTokens(data) {
  if (data?.token) localStorage.setItem('token', data.token);
  if (data?.refreshToken) localStorage.setItem('refreshToken', data.refreshToken);
  if (data?.sessionId) localStorage.setItem('sessionId', data.sessionId);
}

function clearSessionStorage() {
  localStorage.removeItem('token');
  localStorage.removeItem('refreshToken');
  localStorage.removeItem('sessionId');
  localStorage.removeItem('user');
}

export function AuthProvider({ children }) {
  const [user, setUser] = useState(readStoredUser);
  const [loading] = useState(false);
  const [pendingTotp, setPendingTotp] = useState(null);

  const persistSession = async (data, email, contextLabel) => {
    saveSessionTokens(data);
    if (email) {
      try {
        const profileRes = await userService.getProfileByEmail(email);
        const profile = profileRes.data;
        if (profile) {
          data.id = profile.id;
          data.name = profile.name;
          data.balance = profile.balance;
        }
      } catch (e) {
        console.warn(`No se pudo obtener el perfil de usuario en ${contextLabel}:`, e);
      }
    }
    localStorage.setItem('user', JSON.stringify(data));
    setUser(data);
    return data;
  };

  const login = async (email, password) => {
    const res = await authService.login(email, password);
    const data = res.data;

    if (data.totpRequired) {
      setPendingTotp(email);
      return { totpRequired: true };
    }

    return persistSession(data, email, 'login');
  };

  const verifyTotp = async (email, code) => {
    const res = await authService.verifyTotp(email, code);
    const data = await persistSession(res.data, email, 'verifyTotp');
    setPendingTotp(null);
    return data;
  };

  const register = async (name, email, password) => {
    const res = await authService.register(email, password, name);
    const data = res.data;
    if (data?.token) {
      saveSessionTokens(data);
      localStorage.setItem('user', JSON.stringify(data));
      setUser(data);
    }
    return data;
  };

  const logout = () => {
    const token = localStorage.getItem('token');
    const sessionId = localStorage.getItem('sessionId');
    if (token) {
      void authService.logout(sessionId || undefined).catch(() => {});
    }
    clearSessionStorage();
    setUser(null);
    setPendingTotp(null);
  };

  const refreshUser = () => {
    setUser(readStoredUser());
  };

  return (
    <AuthContext.Provider value={{ user, login, register, logout, loading, pendingTotp, verifyTotp, refreshUser, setUser }}>
      {children}
    </AuthContext.Provider>
  );
}

// eslint-disable-next-line react-refresh/only-export-components
export const useAuth = () => useContext(AuthContext);

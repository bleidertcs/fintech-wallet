import { createContext, useContext, useState } from 'react';
import { authService, userService } from '../services/api';

const AuthContext = createContext(null);

export function AuthProvider({ children }) {
  const [user, setUser] = useState(() => {
    const token = localStorage.getItem('token');
    const savedUser = localStorage.getItem('user');
    return token && savedUser ? JSON.parse(savedUser) : null;
  });
  const [loading] = useState(false);
  const [pendingTotp, setPendingTotp] = useState(null); // email waiting for 2FA

  const login = async (email, password) => {
    const res = await authService.login(email, password);
    const data = res.data;

    if (data.totpRequired) {
      setPendingTotp(email);
      return { totpRequired: true };
    }

    localStorage.setItem('token', data.token);
    if (data.refreshToken) {
      localStorage.setItem('refreshToken', data.refreshToken);
    }
    if (data.sessionId) {
      localStorage.setItem('sessionId', data.sessionId);
    }
    try {
      const profileRes = await userService.getProfileByEmail(email);
      const profile = profileRes.data;
      if (profile) {
        data.id = profile.id;
        data.name = profile.name;
        data.balance = profile.balance;
      }
    } catch (e) {
      console.warn("No se pudo obtener el perfil de usuario en login:", e);
    }
    localStorage.setItem('user', JSON.stringify(data));
    setUser(data);
    return data;
  };

  const verifyTotp = async (email, code) => {
    const res = await authService.verifyTotp(email, code);
    const data = res.data;
    localStorage.setItem('token', data.token);
    if (data.refreshToken) {
      localStorage.setItem('refreshToken', data.refreshToken);
    }
    if (data.sessionId) {
      localStorage.setItem('sessionId', data.sessionId);
    }
    try {
      const profileRes = await userService.getProfileByEmail(email);
      const profile = profileRes.data;
      if (profile) {
        data.id = profile.id;
        data.name = profile.name;
        data.balance = profile.balance;
      }
    } catch (e) {
      console.warn("No se pudo obtener el perfil de usuario en verifyTotp:", e);
    }
    localStorage.setItem('user', JSON.stringify(data));
    setUser(data);
    setPendingTotp(null);
    return data;
  };

  const register = async (name, email, password) => {
    const res = await authService.register(email, password, name);
    const data = res.data;
    if (data.token) {
      localStorage.setItem('token', data.token);
    if (data.refreshToken) {
      localStorage.setItem('refreshToken', data.refreshToken);
    }
    if (data.sessionId) {
      localStorage.setItem('sessionId', data.sessionId);
    }
    }
    localStorage.setItem('user', JSON.stringify(data));
    setUser(data);
    return data;
  };

  const logout = () => {
    const token = localStorage.getItem('token');
    const sessionId = localStorage.getItem('sessionId');
    if (token) {
      void authService.logout(sessionId || undefined).catch(() => {});
    }
    localStorage.removeItem('token');
    localStorage.removeItem('refreshToken');
    localStorage.removeItem('sessionId');
    localStorage.removeItem('user');
    setUser(null);
    setPendingTotp(null);
  };

  const refreshUser = () => {
    const savedUser = localStorage.getItem('user');
    if (savedUser) setUser(JSON.parse(savedUser));
  };

  return (
    <AuthContext.Provider value={{ user, login, register, logout, loading, pendingTotp, verifyTotp, refreshUser, setUser }}>
      {children}
    </AuthContext.Provider>
  );
}

// eslint-disable-next-line react-refresh/only-export-components
export const useAuth = () => useContext(AuthContext);

import { useState, useEffect, useCallback } from 'react';
import { useAuth } from '../context/AuthContext';
import { userService, authService, CURRENCIES } from '../services/api';
import api from '../services/api';
import toast from 'react-hot-toast';
import { QRCodeSVG } from 'qrcode.react';
import {
  HiOutlineUser, HiOutlineEnvelope, HiOutlineBanknotes,
  HiOutlineLockClosed, HiOutlineShieldCheck, HiOutlineCurrencyDollar,
  HiOutlineCheckBadge, HiOutlineDevicePhoneMobile,
} from 'react-icons/hi2';

export default function Profile() {
  const { user, setUser } = useAuth();
  const [profile, setProfile] = useState(null);
  const [loading, setLoading] = useState(true);
  // Password
  const [showPassword, setShowPassword] = useState(false);
  const [oldPassword, setOldPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [changingPw, setChangingPw] = useState(false);
  // 2FA
  const [show2FA, setShow2FA] = useState(false);
  const [totpSetup, setTotpSetup] = useState(null);
  const [totpCode, setTotpCode] = useState('');
  // Verification
  const [sendingVerification, setSendingVerification] = useState(false);
  // Settings
  const [showSettings, setShowSettings] = useState(false);
  const [dailyLimit, setDailyLimit] = useState('');
  const [currency, setCurrency] = useState('');
  // Active sessions
  const [showSessions, setShowSessions] = useState(false);
  const [sessions, setSessions] = useState([]);
  const [loadingSessions, setLoadingSessions] = useState(false);
  const currentSessionId = typeof window !== 'undefined' ? localStorage.getItem('sessionId') : null;

  const loadProfile = useCallback(async () => {
    if (!user?.email) return;
    try {
      let me = null;
      try {
        const res = await userService.getProfileByEmail(user.email);
        me = res.data;
      } catch {
        try {
          const createRes = await userService.create({
            name: user.email.split('@')[0],
            email: user.email,
            balance: 10000,
          });
          me = createRes.data;
        } catch (createErr) {
          console.error('Error auto-creating profile:', createErr);
        }
      }
      setProfile(me);
      if (me) {
        setDailyLimit(me.dailyLimit?.toString() || '50000');
        setCurrency(me.currency || 'VES');
      }

      // Refresh auth status (verified, totpEnabled) from backend
      try {
        const authRes = await authService.getMe(user.email);
        const fresh = authRes.data;
        const updated = { ...user, verified: fresh.verified, totpEnabled: fresh.totpEnabled, role: fresh.role };
        localStorage.setItem('user', JSON.stringify(updated));
        setUser(updated);
      } catch (e) { console.error('Error refreshing auth status:', e); }
    } catch (err) { console.error(err); }
    finally { setLoading(false); }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [user?.email, setUser]);

  useEffect(() => {
    if (user?.email) {
      void Promise.resolve().then(() => loadProfile());
    }
  }, [user?.email, loadProfile]);

  const handleChangePassword = async (e) => {
    e.preventDefault();
    if (newPassword.length < 6) { toast.error('Minimo 6 caracteres'); return; }
    setChangingPw(true);
    try {
      await api.put('/auth/change-password', { email: user.email, oldPassword, newPassword });
      toast.success('Contrasena cambiada!');
      setOldPassword(''); setNewPassword(''); setShowPassword(false);
    } catch (err) { toast.error(err.response?.data?.message || 'Error'); }
    finally { setChangingPw(false); }
  };

  const handleSetup2FA = async () => {
    try {
      const res = await authService.setupTotp(user.email);
      setTotpSetup(res.data);
    } catch { toast.error('Error al configurar 2FA'); }
  };

  const handleEnable2FA = async () => {
    try {
      await authService.enableTotp(user.email, totpCode);
      toast.success('2FA activado!');
      const updated = { ...user, totpEnabled: true };
      localStorage.setItem('user', JSON.stringify(updated));
      setUser(updated);
      setTotpSetup(null); setTotpCode(''); setShow2FA(false);
    } catch (err) { toast.error(err.response?.data?.message || 'Codigo invalido'); }
  };

  const handleDisable2FA = async () => {
    try {
      await authService.disableTotp(user.email);
      toast.success('2FA desactivado');
      const updated = { ...user, totpEnabled: false };
      localStorage.setItem('user', JSON.stringify(updated));
      setUser(updated);
    } catch { toast.error('Error'); }
  };

  const handleResendVerification = async () => {
    setSendingVerification(true);
    try {
      await authService.resendVerification(user.email);
      toast.success('Email de verificacion enviado! Revisa tu bandeja de entrada.');
    } catch (err) {
      toast.error(err.response?.data?.message || 'Error al enviar el email');
    } finally {
      setSendingVerification(false);
    }
  };

  const handleSaveSettings = async () => {
    try {
      await userService.updateSettings(profile.id, { dailyLimit, currency });
      toast.success('Configuracion guardada!');
      loadProfile();
    } catch { toast.error('Error al guardar'); }
  };

  if (loading) return <div className="flex items-center justify-center h-64"><div className="animate-spin rounded-full h-12 w-12 border-t-2 border-emerald-500"></div></div>;

  return (
    <div className="max-w-lg mx-auto space-y-6">
      <div>
        <h1 className="text-xl sm:text-2xl font-bold text-gray-900 dark:text-white">Mi Perfil</h1>
        <p className="text-gray-500 dark:text-gray-400 mt-1">Informacion y configuracion</p>
      </div>

      {/* User card */}
      <div className="bg-white dark:bg-gray-900 border border-gray-200 dark:border-gray-800 rounded-xl overflow-hidden">
        <div className="bg-gradient-to-br from-emerald-600 to-emerald-800 p-8 flex items-center justify-center">
          <div className="w-20 h-20 bg-white/20 rounded-full flex items-center justify-center">
            <span className="text-3xl font-bold text-white">{profile?.name?.charAt(0)?.toUpperCase() || '?'}</span>
          </div>
        </div>
        <div className="p-4 space-y-3">
          <div className="flex items-center gap-4 p-3 bg-gray-50 dark:bg-gray-800/50 rounded-lg">
            <HiOutlineUser className="w-5 h-5 text-gray-400 shrink-0" />
            <div><p className="text-xs text-gray-500">Nombre</p><p className="text-sm font-medium text-gray-900 dark:text-white">{profile?.name}</p></div>
          </div>
          <div className="flex items-center gap-4 p-3 bg-gray-50 dark:bg-gray-800/50 rounded-lg">
            <HiOutlineEnvelope className="w-5 h-5 text-gray-400 shrink-0" />
            <div className="flex-1"><p className="text-xs text-gray-500">Email</p><p className="text-sm font-medium text-gray-900 dark:text-white">{profile?.email}</p></div>
            {user.verified ? (
              <span className="flex items-center gap-1 text-xs text-emerald-600 dark:text-emerald-400"><HiOutlineCheckBadge className="w-4 h-4" />Verificado</span>
            ) : (
              <button
                onClick={handleResendVerification}
                disabled={sendingVerification}
                className="flex items-center gap-1 text-xs bg-yellow-100 dark:bg-yellow-500/10 text-yellow-700 dark:text-yellow-400 px-3 py-1.5 rounded-lg hover:bg-yellow-200 dark:hover:bg-yellow-500/20 transition-colors font-medium disabled:opacity-50"
              >
                <HiOutlineEnvelope className="w-3.5 h-3.5" />
                {sendingVerification ? 'Enviando...' : 'Verificar'}
              </button>
            )}
          </div>
          <div className="flex items-center gap-4 p-3 bg-gray-50 dark:bg-gray-800/50 rounded-lg">
            <HiOutlineBanknotes className="w-5 h-5 text-gray-400 shrink-0" />
            <div><p className="text-xs text-gray-500">Balance</p><p className="text-sm font-medium text-emerald-600 dark:text-emerald-400">{CURRENCIES[profile?.currency || 'VES']?.symbol}{profile?.balance?.toLocaleString('es-VE', { minimumFractionDigits: 2 })}</p></div>
          </div>
          <div className="flex items-center gap-4 p-3 bg-gray-50 dark:bg-gray-800/50 rounded-lg">
            <HiOutlineShieldCheck className="w-5 h-5 text-gray-400 shrink-0" />
            <div><p className="text-xs text-gray-500">2FA</p><p className="text-sm font-medium text-gray-900 dark:text-white">{user.totpEnabled ? 'Activado' : 'Desactivado'}</p></div>
          </div>
        </div>
      </div>

      {/* Settings: Currency + Daily Limit */}
      <div className="bg-white dark:bg-gray-900 border border-gray-200 dark:border-gray-800 rounded-xl">
        <button onClick={() => setShowSettings(!showSettings)} className="w-full flex items-center gap-3 p-4 text-left">
          <HiOutlineCurrencyDollar className="w-5 h-5 text-gray-400" />
          <span className="text-sm font-medium text-gray-900 dark:text-white">Moneda y Limite diario</span>
          <span className="ml-auto text-gray-400 text-sm">{showSettings ? '▲' : '▼'}</span>
        </button>
        {showSettings && (
          <div className="px-4 pb-4 space-y-4 border-t border-gray-100 dark:border-gray-800 pt-4">
            <div>
              <label className="block text-sm text-gray-600 dark:text-gray-400 mb-1">Moneda</label>
              <select value={currency} onChange={(e) => setCurrency(e.target.value)}
                className="w-full px-4 py-2 bg-gray-50 dark:bg-gray-800 border border-gray-300 dark:border-gray-700 rounded-lg text-gray-900 dark:text-white text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500">
                {Object.entries(CURRENCIES).map(([code, { name }]) => (
                  <option key={code} value={code}>{code} - {name}</option>
                ))}
              </select>
            </div>
            <div>
              <label className="block text-sm text-gray-600 dark:text-gray-400 mb-1">Limite diario de transferencia</label>
              <input type="number" value={dailyLimit} onChange={(e) => setDailyLimit(e.target.value)}
                className="w-full px-4 py-2 bg-gray-50 dark:bg-gray-800 border border-gray-300 dark:border-gray-700 rounded-lg text-gray-900 dark:text-white text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500"
              />
            </div>
            <button onClick={handleSaveSettings} className="w-full py-2 bg-emerald-600 hover:bg-emerald-700 text-white font-medium rounded-lg text-sm">Guardar</button>
          </div>
        )}
      </div>

      {/* 2FA */}
      <div className="bg-white dark:bg-gray-900 border border-gray-200 dark:border-gray-800 rounded-xl">
        <button onClick={() => setShow2FA(!show2FA)} className="w-full flex items-center gap-3 p-4 text-left">
          <HiOutlineShieldCheck className="w-5 h-5 text-gray-400" />
          <span className="text-sm font-medium text-gray-900 dark:text-white">Autenticacion de dos factores (2FA)</span>
          <span className="ml-auto text-gray-400 text-sm">{show2FA ? '▲' : '▼'}</span>
        </button>
        {show2FA && (
          <div className="px-4 pb-4 space-y-4 border-t border-gray-100 dark:border-gray-800 pt-4">
            {user.totpEnabled ? (
              <div className="space-y-3">
                <p className="text-sm text-emerald-600 dark:text-emerald-400 font-medium">2FA esta activo</p>
                <button onClick={handleDisable2FA} className="w-full py-2 bg-red-600 hover:bg-red-700 text-white font-medium rounded-lg text-sm">Desactivar 2FA</button>
              </div>
            ) : totpSetup ? (
              <div className="space-y-4">
                <p className="text-sm text-gray-600 dark:text-gray-400">Escanea este QR con Google Authenticator:</p>
                <div className="flex justify-center">
                  <div className="bg-white p-3 rounded-lg">
                    <QRCodeSVG value={totpSetup.otpAuthUri} size={180} />
                  </div>
                </div>
                <p className="text-xs text-gray-500 text-center break-all">Secret: {totpSetup.secret}</p>
                <div>
                  <label className="block text-sm text-gray-600 dark:text-gray-400 mb-1">Ingresa el codigo de la app</label>
                  <input type="text" value={totpCode} onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, '').slice(0, 6))}
                    className="w-full px-4 py-2 bg-gray-50 dark:bg-gray-800 border border-gray-300 dark:border-gray-700 rounded-lg text-gray-900 dark:text-white text-center text-xl tracking-widest font-mono focus:outline-none focus:ring-2 focus:ring-emerald-500"
                    placeholder="000000" maxLength={6}
                  />
                </div>
                <button onClick={handleEnable2FA} disabled={totpCode.length !== 6}
                  className="w-full py-2 bg-emerald-600 hover:bg-emerald-700 text-white font-medium rounded-lg text-sm disabled:opacity-50">
                  Verificar y activar
                </button>
              </div>
            ) : (
              <div className="space-y-3">
                <p className="text-sm text-gray-600 dark:text-gray-400">Agrega una capa extra de seguridad con Google Authenticator</p>
                <button onClick={handleSetup2FA} className="w-full py-2 bg-emerald-600 hover:bg-emerald-700 text-white font-medium rounded-lg text-sm">Configurar 2FA</button>
              </div>
            )}
          </div>
        )}
      </div>

      {/* Change password */}
      <div className="bg-white dark:bg-gray-900 border border-gray-200 dark:border-gray-800 rounded-xl">
        <button onClick={() => setShowPassword(!showPassword)} className="w-full flex items-center gap-3 p-4 text-left">
          <HiOutlineLockClosed className="w-5 h-5 text-gray-400" />
          <span className="text-sm font-medium text-gray-900 dark:text-white">Cambiar contrasena</span>
          <span className="ml-auto text-gray-400 text-sm">{showPassword ? '▲' : '▼'}</span>
        </button>
        {showPassword && (
          <form onSubmit={handleChangePassword} className="px-4 pb-4 space-y-4 border-t border-gray-100 dark:border-gray-800 pt-4">
            <div>
              <label className="block text-sm text-gray-600 dark:text-gray-400 mb-1">Contrasena actual</label>
              <input type="password" value={oldPassword} onChange={(e) => setOldPassword(e.target.value)} required
                className="w-full px-4 py-2 bg-gray-50 dark:bg-gray-800 border border-gray-300 dark:border-gray-700 rounded-lg text-gray-900 dark:text-white text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500" />
            </div>
            <div>
              <label className="block text-sm text-gray-600 dark:text-gray-400 mb-1">Nueva contrasena</label>
              <input type="password" value={newPassword} onChange={(e) => setNewPassword(e.target.value)} required minLength={6}
                className="w-full px-4 py-2 bg-gray-50 dark:bg-gray-800 border border-gray-300 dark:border-gray-700 rounded-lg text-gray-900 dark:text-white text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500" />
            </div>
            <button type="submit" disabled={changingPw} className="w-full py-2 bg-emerald-600 hover:bg-emerald-700 text-white font-medium rounded-lg text-sm disabled:opacity-50">
              {changingPw ? 'Cambiando...' : 'Cambiar contrasena'}
            </button>
          </form>
        )}
      </div>

      {/* Active Sessions */}
      <div className="bg-white dark:bg-gray-900 border border-gray-200 dark:border-gray-800 rounded-xl">
        <button
          onClick={async () => {
            const next = !showSessions;
            setShowSessions(next);
            if (next) {
              setLoadingSessions(true);
              try {
                const res = await authService.getSessions();
                setSessions(Array.isArray(res.data) ? res.data : []);
              } catch {
                toast.error('No se pudieron cargar las sesiones activas');
              } finally {
                setLoadingSessions(false);
              }
            }
          }}
          className="w-full flex items-center gap-3 p-4 text-left"
        >
          <HiOutlineDevicePhoneMobile className="w-5 h-5 text-gray-400" />
          <span className="text-sm font-medium text-gray-900 dark:text-white">Sesiones activas</span>
          <span className="ml-auto text-gray-400 text-sm">{showSessions ? '▲' : '▼'}</span>
        </button>
        {showSessions && (
          <div className="px-4 pb-4 space-y-3 border-t border-gray-100 dark:border-gray-800 pt-4">
            {loadingSessions ? (
              <p className="text-xs text-gray-500">Cargando sesiones...</p>
            ) : sessions.length === 0 ? (
              <p className="text-xs text-gray-500">No hay sesiones activas registradas.</p>
            ) : (
              sessions.map((session) => (
                <div
                  key={session.sessionId}
                  className="flex items-center justify-between gap-3 p-3 rounded-lg bg-gray-50 dark:bg-gray-800 border border-gray-200 dark:border-gray-700"
                >
                  <div className="min-w-0">
                    <p className="text-xs font-medium text-gray-900 dark:text-white truncate">
                      {session.userAgent || 'Dispositivo desconocido'}
                      {session.sessionId === currentSessionId ? ' (Actual)' : ''}
                    </p>
                    <p className="text-xs text-gray-500">
                      IP: {session.ip || 'Unknown'} · Activa: {new Date(session.lastActiveAt).toLocaleString()}
                    </p>
                  </div>
                  <button
                    onClick={async () => {
                      try {
                        await authService.revokeSession(session.sessionId);
                        setSessions((prev) => prev.filter((s) => s.sessionId !== session.sessionId));
                        toast.success('Sesion cerrada');
                      } catch {
                        toast.error('Error al cerrar la sesion');
                      }
                    }}
                    className="shrink-0 px-3 py-1.5 text-xs font-medium text-red-600 hover:bg-red-50 dark:hover:bg-red-900/20 border border-red-200 dark:border-red-800 rounded-lg"
                  >
                    Cerrar sesion
                  </button>
                </div>
              ))
            )}
          </div>
        )}
      </div>
    </div>
  );
}

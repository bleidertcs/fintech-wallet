import { useState, useEffect, useRef, useCallback } from 'react';
import { useAuth } from '../context/AuthContext';
import { useNavigate } from 'react-router-dom';
import { userService, transactionService } from '../services/api';
import { QRCodeSVG } from 'qrcode.react';
import { Html5QrcodeScanner } from 'html5-qrcode';
import toast from 'react-hot-toast';
import { HiOutlineQrCode, HiOutlineCamera, HiOutlineArrowPath } from 'react-icons/hi2';

export default function QRPage() {
  const { user } = useAuth();
  const navigate = useNavigate();
  const [profile, setProfile] = useState(null);
  const [mode, setMode] = useState('show'); // show or scan
  const [scannedUser, setScannedUser] = useState(null);
  const [scannedIntent, setScannedIntent] = useState(null);
  const [dynamicAmount, setDynamicAmount] = useState('');
  const [dynamicDescription, setDynamicDescription] = useState('');
  const [qrIntent, setQrIntent] = useState(null);
  const [creatingIntent, setCreatingIntent] = useState(false);
  const [nowMs, setNowMs] = useState(() => Date.now());
  const scannerRef = useRef(null);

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
    } catch (err) {
      console.error(err);
    }
  }, [user]);

  const onScanSuccess = useCallback(async (text) => {
    try {
      const data = JSON.parse(text);
      if (data.type === 'fintech-pay-intent' && data.intentId) {
        const intentRes = await transactionService.getQrIntent(data.intentId);
        const activeIntent = intentRes.data;
        const userRes = await userService.getById(activeIntent.recipientId);
        setScannedIntent(activeIntent);
        setScannedUser(userRes.data);
        if (scannerRef.current) {
          scannerRef.current.clear().catch(() => {});
          scannerRef.current = null;
        }
      } else if (data.type === 'fintech-pay' && data.userId) {
        const userRes = await userService.getById(data.userId);
        setScannedIntent(null);
        setScannedUser(userRes.data);
        if (scannerRef.current) {
          scannerRef.current.clear().catch(() => {});
          scannerRef.current = null;
        }
      }
    } catch (e) {
      toast.error(e.response?.data?.message || 'Código QR dinámico inválido o expirado');
    }
  }, []);

  const handleCreateDynamicQr = async (e) => {
    e.preventDefault();
    if (!profile?.id) return;
    setCreatingIntent(true);
    try {
      const payload = {
        recipientId: profile.id,
        ...(dynamicAmount ? { amount: parseFloat(dynamicAmount) } : {}),
        ...(dynamicDescription ? { description: dynamicDescription } : {}),
        ttlSeconds: 300,
      };
      const res = await transactionService.createQrIntent(payload);
      setNowMs(Date.now());
      setQrIntent(res.data);
      toast.success('QR dinámico de un solo uso generado');
    } catch (err) {
      toast.error(err.response?.data?.message || 'No se pudo generar el QR dinámico');
    } finally {
      setCreatingIntent(false);
    }
  };

  useEffect(() => {
    if (!qrIntent?.expiresAt) {
      return undefined;
    }
    const id = setInterval(() => {
      setNowMs(Date.now());
    }, 1000);
    return () => clearInterval(id);
  }, [qrIntent]);

  const secondsLeft = qrIntent?.expiresAt
    ? Math.max(0, Math.floor((new Date(qrIntent.expiresAt).getTime() - nowMs) / 1000))
    : 0;

  const onScanError = useCallback(() => {}, []);

  useEffect(() => {
    void Promise.resolve().then(() => loadProfile());
  }, [loadProfile]);

  useEffect(() => {
    if (mode === 'scan' && !scannerRef.current) {
      const scanner = new Html5QrcodeScanner('qr-reader', {
        fps: 10,
        qrbox: { width: 250, height: 250 },
      });
      scanner.render(onScanSuccess, onScanError);
      scannerRef.current = scanner;
    }

    return () => {
      if (scannerRef.current) {
        scannerRef.current.clear().catch(() => {});
        scannerRef.current = null;
      }
    };
  }, [mode, onScanSuccess, onScanError]);

  const qrData = qrIntent
    ? JSON.stringify({
        type: 'fintech-pay-intent',
        intentId: qrIntent.intentId,
        userId: qrIntent.recipientId,
        amount: qrIntent.amount,
        currency: qrIntent.currency,
        expiresAt: qrIntent.expiresAt,
      })
    : profile
      ? JSON.stringify({ type: 'fintech-pay', userId: profile.id, name: profile.name, email: profile.email })
      : '';

  return (
    <div className="max-w-lg mx-auto space-y-6">
      <div>
        <h1 className="text-xl sm:text-2xl font-bold text-gray-900 dark:text-white">QR de Pago</h1>
        <p className="text-gray-500 dark:text-gray-400 mt-1">Genera un QR dinámico de un solo uso o escanea un cobro</p>
      </div>

      <div className="flex bg-gray-100 dark:bg-gray-800 rounded-lg p-1">
        <button
          onClick={() => { setMode('show'); setScannedUser(null); setScannedIntent(null); }}
          className={`flex-1 flex items-center justify-center gap-2 py-3 rounded-lg text-sm font-medium transition-colors ${
            mode === 'show' ? 'bg-emerald-600 text-white' : 'text-gray-600 dark:text-gray-400'
          }`}
        >
          <HiOutlineQrCode className="w-4 h-4" />
          Mi QR
        </button>
        <button
          onClick={() => setMode('scan')}
          className={`flex-1 flex items-center justify-center gap-2 py-3 rounded-lg text-sm font-medium transition-colors ${
            mode === 'scan' ? 'bg-emerald-600 text-white' : 'text-gray-600 dark:text-gray-400'
          }`}
        >
          <HiOutlineCamera className="w-4 h-4" />
          Escanear
        </button>
      </div>

      {mode === 'show' && profile && (
        <div className="bg-white dark:bg-gray-900 border border-gray-200 dark:border-gray-800 rounded-xl p-6 sm:p-8 flex flex-col items-center space-y-5">
          <div className="bg-white p-4 rounded-xl">
            <QRCodeSVG value={qrData} size={200} level="H" />
          </div>
          {qrIntent ? (
            <div className="text-center space-y-1">
              <span className="inline-block px-2.5 py-0.5 rounded-full text-xs font-medium bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-400">
                QR Dinámico • Uso único ({secondsLeft > 0 ? `expira en ${secondsLeft}s` : 'expirado'})
              </span>
              {qrIntent.amount && (
                <p className="text-lg font-bold text-gray-900 dark:text-white">
                  Bs. {Number(qrIntent.amount).toLocaleString('es-VE', { minimumFractionDigits: 2 })}
                </p>
              )}
              {qrIntent.description && (
                <p className="text-xs text-gray-500 dark:text-gray-400">{qrIntent.description}</p>
              )}
            </div>
          ) : (
            <div className="text-center">
              <p className="text-lg font-semibold text-gray-900 dark:text-white">{profile.name}</p>
              <p className="text-sm text-gray-500 dark:text-gray-400">{profile.email}</p>
              <p className="text-xs text-gray-400 mt-1">QR estático o genera un cobro dinámico debajo</p>
            </div>
          )}

          <form onSubmit={handleCreateDynamicQr} className="w-full space-y-3 pt-2 border-t border-gray-100 dark:border-gray-800">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <input
                type="number"
                step="0.01"
                min="0.01"
                value={dynamicAmount}
                onChange={(e) => setDynamicAmount(e.target.value)}
                placeholder="Monto fijo (opcional)"
                className="w-full px-3 py-2 bg-gray-50 dark:bg-gray-800 border border-gray-300 dark:border-gray-700 rounded-lg text-sm text-gray-900 dark:text-white focus:outline-none focus:ring-2 focus:ring-emerald-500"
              />
              <input
                type="text"
                value={dynamicDescription}
                onChange={(e) => setDynamicDescription(e.target.value)}
                placeholder="Concepto (opcional)"
                className="w-full px-3 py-2 bg-gray-50 dark:bg-gray-800 border border-gray-300 dark:border-gray-700 rounded-lg text-sm text-gray-900 dark:text-white focus:outline-none focus:ring-2 focus:ring-emerald-500"
              />
            </div>
            <button
              type="submit"
              disabled={creatingIntent}
              className="w-full flex items-center justify-center gap-2 py-2.5 bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white text-sm font-medium rounded-lg transition-colors"
            >
              <HiOutlineArrowPath className="w-4 h-4" />
              {qrIntent ? 'Regenerar QR Dinámico' : 'Generar QR Dinámico (Uso único)'}
            </button>
          </form>
        </div>
      )}

      {mode === 'scan' && !scannedUser && (
        <div className="bg-white dark:bg-gray-900 border border-gray-200 dark:border-gray-800 rounded-xl p-4 overflow-hidden">
          <div id="qr-reader" className="w-full"></div>
        </div>
      )}

      {scannedUser && (
        <div className="bg-white dark:bg-gray-900 border border-gray-200 dark:border-gray-800 rounded-xl p-6 space-y-4">
          <div className="text-center">
            <div className="w-16 h-16 bg-emerald-600 rounded-full flex items-center justify-center text-white text-2xl font-bold mx-auto">
              {scannedUser.name?.charAt(0)?.toUpperCase()}
            </div>
            <p className="text-lg font-semibold text-gray-900 dark:text-white mt-3">{scannedUser.name}</p>
            <p className="text-sm text-gray-500">{scannedUser.email}</p>
            {scannedIntent && (
              <div className="mt-2 space-y-1">
                <span className="inline-block px-2.5 py-0.5 rounded-full text-xs font-medium bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-400">
                  Intento QR Dinámico (Uso único)
                </span>
                {scannedIntent.amount && (
                  <p className="text-base font-bold text-emerald-600 dark:text-emerald-400">
                    Monto: Bs. {Number(scannedIntent.amount).toLocaleString('es-VE', { minimumFractionDigits: 2 })}
                  </p>
                )}
              </div>
            )}
          </div>
          <button
            onClick={() =>
              navigate('/transfer', {
                state: {
                  selectedUser: scannedUser,
                  qrIntentId: scannedIntent?.intentId,
                  presetAmount: scannedIntent?.amount,
                },
              })
            }
            className="w-full py-3 bg-emerald-600 hover:bg-emerald-700 text-white font-medium rounded-lg transition-colors"
          >
            {scannedIntent ? `Pagar QR a ${scannedUser.name}` : `Transferir a ${scannedUser.name}`}
          </button>
        </div>
      )}
    </div>
  );
}

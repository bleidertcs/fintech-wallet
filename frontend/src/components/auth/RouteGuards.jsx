import { Link, Navigate, Outlet, useLocation } from 'react-router-dom';
import { useAuth } from '../../context/AuthContext';

export function ProtectedRoute({ children }) {
  const { user, loading } = useAuth();
  const location = useLocation();

  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center text-sm text-slate-500">
        Verificando sesión...
      </div>
    );
  }

  const token = typeof window !== 'undefined' ? localStorage.getItem('token') : null;
  if (!user || !token) {
    return <Navigate to="/login" state={{ from: location }} replace />;
  }

  return children ?? <Outlet />;
}

export function AdminRoute({ children }) {
  const { user } = useAuth();
  const isAdmin = String(user?.role || '').toUpperCase() === 'ADMIN';

  if (!isAdmin) {
    return (
      <div className="flex min-h-[60vh] items-center justify-center p-6">
        <div className="w-full max-w-md rounded-2xl border border-amber-200 bg-white p-8 text-center shadow-sm dark:border-amber-900/50 dark:bg-slate-900">
          <h2 className="text-lg font-semibold text-slate-900 dark:text-slate-100">
            Acceso restringido
          </h2>
          <p className="mt-2 text-sm text-slate-600 dark:text-slate-400">
            Esta sección requiere permisos de administrador.
          </p>
          <Link
            to="/"
            className="mt-5 inline-block rounded-lg bg-teal-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-teal-700"
          >
            Volver al panel
          </Link>
        </div>
      </div>
    );
  }

  return children ?? <Outlet />;
}

import { Link, useLocation, useNavigate } from 'react-router-dom';
import { LogOut, Plus, LayoutDashboard } from 'lucide-react';
import { useAuth } from '../context/AuthContext';

export default function Navbar() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();

  const handleLogout = async () => {
    await logout();
    navigate('/');
  };

  return (
    <header className="sticky top-0 z-30 border-b border-[#E5E1D8] bg-[#FAF8F4]/90 backdrop-blur-md">
      <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-4 sm:px-6">
        <Link to="/" className="group flex items-center gap-2.5">
          <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-[#141619] text-[#FAF8F4] font-serif text-lg transition-transform group-hover:-rotate-3">
            Q
          </span>
          <div className="flex items-baseline gap-2">
            <span className="font-serif text-2xl tracking-tight text-[#141619]">Quorum</span>
            <span className="hidden sm:inline-flex items-center gap-1.5 rounded-full border border-[#E5E1D8] bg-white px-2 py-0.5 font-mono text-[10px] uppercase tracking-wider text-[#5B616A]">
              <span className="h-1.5 w-1.5 rounded-full bg-[#059669] live-dot" />
              Live Studio
            </span>
          </div>
        </Link>

        <nav className="flex items-center gap-2 sm:gap-3">
          {user ? (
            <>
              {location.pathname !== '/dashboard' && (
                <Link
                  to="/dashboard"
                  className="inline-flex items-center gap-1.5 rounded-lg border border-[#E5E1D8] bg-white px-3 py-1.5 text-sm font-medium text-[#141619] transition hover:border-[#141619]/30"
                >
                  <LayoutDashboard className="h-4 w-4" />
                  <span>Studio</span>
                </Link>
              )}
              <span className="hidden md:inline-block rounded-lg bg-[#F1EEE7] px-3 py-1.5 text-xs font-medium text-[#5B616A]">
                {user.name}
              </span>
              <button
                type="button"
                onClick={handleLogout}
                className="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm font-medium text-[#5B616A] transition hover:bg-[#F1EEE7] hover:text-[#141619]"
              >
                <LogOut className="h-4 w-4" />
                <span className="hidden sm:inline">Sign out</span>
              </button>
            </>
          ) : (
            <>
              <Link
                to="/auth"
                className="rounded-lg px-3 py-1.5 text-sm font-medium text-[#5B616A] transition hover:bg-[#F1EEE7] hover:text-[#141619]"
              >
                Sign in
              </Link>
              <Link
                to="/auth?mode=register"
                className="inline-flex items-center gap-1.5 rounded-lg bg-[#141619] px-3.5 py-2 text-sm font-medium text-[#FAF8F4] transition hover:bg-[#2563EB]"
              >
                <Plus className="h-4 w-4" />
                <span>Create poll</span>
              </Link>
            </>
          )}
        </nav>
      </div>
    </header>
  );
}

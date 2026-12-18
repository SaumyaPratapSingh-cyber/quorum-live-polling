import { useEffect, useState } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowRight, Loader2 } from 'lucide-react';
import { useAuth } from '../context/AuthContext';

export default function AuthPage() {
  const { user, login, register } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();

  const isRegister = searchParams.get('mode') === 'register';
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const destination = location.state?.from || '/dashboard';

  useEffect(() => {
    if (user) {
      navigate(destination, { replace: true });
    }
  }, [user, navigate, destination]);

  const toggleMode = () => {
    setError('');
    setSearchParams(isRegister ? {} : { mode: 'register' });
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    setError('');

    if (isRegister && name.trim().length < 2) {
      setError('Please enter your name (at least 2 characters)');
      return;
    }
    if (!email.trim().includes('@')) {
      setError('Please enter a valid email address');
      return;
    }
    if (password.length < 8) {
      setError('Password must be at least 8 characters');
      return;
    }

    setSubmitting(true);
    try {
      if (isRegister) {
        await register(name.trim(), email.trim(), password);
      } else {
        await login(email.trim(), password);
      }
      navigate(destination, { replace: true });
    } catch (err) {
      setError(err.message || 'Authentication failed');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <main className="editorial-grid flex min-h-[calc(100vh-4rem)] items-center justify-center px-4 py-12">
      <div className="w-full max-w-md rounded-2xl border border-[#E5E1D8] bg-white p-7 shadow-xl shadow-[#141619]/5">
        <p className="font-mono text-xs uppercase tracking-widest text-[#2563EB]">
          {isRegister ? 'Creator Onboarding' : 'Creator Access'}
        </p>
        <h1 className="mt-1.5 font-serif text-4xl text-[#141619]">
          {isRegister ? 'Create your studio' : 'Welcome back'}
        </h1>
        <p className="mt-1.5 text-sm text-[#5B616A]">
          {isRegister
            ? 'Sign up once to create, lock, reveal, and project live polls.'
            : 'Sign in to manage your polls and live stage rooms.'}
        </p>

        {error && (
          <div className="mt-4 rounded-xl border border-[#DC2626]/20 bg-[#DC2626]/5 px-3.5 py-2.5 text-sm text-[#DC2626]">
            {error}
          </div>
        )}

        <form onSubmit={handleSubmit} className="mt-6 space-y-4">
          {isRegister && (
            <div>
              <label htmlFor="auth-name" className="block text-xs font-semibold text-[#141619]">
                Your Name
              </label>
              <input
                id="auth-name"
                type="text"
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Alex Rivera"
                className="mt-1.5 w-full rounded-xl border border-[#E5E1D8] bg-[#FAF8F4] px-3.5 py-2.5 text-sm text-[#141619] focus:border-[#2563EB] focus:bg-white focus:outline-none"
              />
            </div>
          )}

          <div>
            <label htmlFor="auth-email" className="block text-xs font-semibold text-[#141619]">
              Email Address
            </label>
            <input
              id="auth-email"
              type="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="you@example.com"
              className="mt-1.5 w-full rounded-xl border border-[#E5E1D8] bg-[#FAF8F4] px-3.5 py-2.5 text-sm text-[#141619] focus:border-[#2563EB] focus:bg-white focus:outline-none"
            />
          </div>

          <div>
            <label htmlFor="auth-password" className="block text-xs font-semibold text-[#141619]">
              Password
            </label>
            <input
              id="auth-password"
              type="password"
              required
              minLength={8}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="Minimum 8 characters"
              className="mt-1.5 w-full rounded-xl border border-[#E5E1D8] bg-[#FAF8F4] px-3.5 py-2.5 text-sm text-[#141619] focus:border-[#2563EB] focus:bg-white focus:outline-none"
            />
          </div>

          <button
            type="submit"
            disabled={submitting}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-[#141619] px-4 py-3 text-sm font-semibold text-white transition hover:bg-[#2563EB] disabled:opacity-60"
          >
            {submitting ? (
              <Loader2 className="h-4 w-4 animate-spin" />
            ) : (
              <>
                <span>{isRegister ? 'Create account' : 'Sign in'}</span>
                <ArrowRight className="h-4 w-4" />
              </>
            )}
          </button>
        </form>

        <div className="mt-6 border-t border-[#E5E1D8] pt-4 text-center text-sm text-[#5B616A]">
          {isRegister ? 'Already have an account?' : "Don't have an account yet?"}{' '}
          <button
            type="button"
            onClick={toggleMode}
            className="font-semibold text-[#2563EB] hover:underline"
          >
            {isRegister ? 'Sign in' : 'Create one'}
          </button>
        </div>
      </div>
    </main>
  );
}

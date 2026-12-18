import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ArrowRight, EyeOff, Lock, QrCode, ShieldCheck, Zap } from 'lucide-react';
import { useAuth } from '../context/AuthContext';

export default function HomePage() {
  const { user } = useAuth();
  const navigate = useNavigate();
  const [joinInput, setJoinInput] = useState('');
  const [joinError, setJoinError] = useState('');

  const handleJoin = (e) => {
    e.preventDefault();
    const raw = joinInput.trim();
    if (!raw) {
      setJoinError('Enter a poll code or paste a share link');
      return;
    }

    // Extract short code whether user pasted a full URL or just the code.
    let code = raw;
    const match = raw.match(/\/p\/([a-zA-Z0-9]+)/);
    if (match) {
      code = match[1];
    }
    code = code.toLowerCase().replace(/[^a-z0-9]/g, '');
    if (code.length < 4 || code.length > 16) {
      setJoinError('Poll codes are 4–16 alphanumeric characters');
      return;
    }
    setJoinError('');
    navigate(`/p/${code}`);
  };

  return (
    <main className="editorial-grid min-h-[calc(100vh-4rem)]">
      <div className="mx-auto max-w-6xl px-4 py-12 sm:px-6 lg:py-20">
        <div className="grid items-center gap-12 lg:grid-cols-12">
          <div className="lg:col-span-7">
            <div className="inline-flex items-center gap-2 rounded-full border border-[#E5E1D8] bg-white px-3.5 py-1.5 text-xs font-medium text-[#5B616A] shadow-2xs">
              <span className="h-2 w-2 rounded-full bg-[#059669] live-dot" />
              <span>Real-time Redis engine • Zero-refresh live results</span>
            </div>

            <h1 className="mt-6 font-serif text-5xl leading-[1.04] tracking-tight text-[#141619] sm:text-6xl lg:text-7xl">
              Ask the room. <br />
              <span className="italic text-[#2563EB]">Watch</span> answers land live.
            </h1>

            <p className="mt-5 max-w-xl text-base leading-relaxed text-[#5B616A] sm:text-lg">
              Create a poll in seconds, project a scannable QR code on stage, and stream every
              vote across every screen instantaneously—without forcing your audience to sign in.
            </p>

            <div className="mt-8 flex flex-wrap items-center gap-3">
              <Link
                to={user ? '/dashboard' : '/auth?mode=register'}
                className="inline-flex items-center gap-2 rounded-xl bg-[#141619] px-5 py-3 text-sm font-semibold text-[#FAF8F4] transition hover:bg-[#2563EB]"
              >
                <span>{user ? 'Open Creator Studio' : 'Start Creating Polls'}</span>
                <ArrowRight className="h-4 w-4" />
              </Link>
              {!user && (
                <Link
                  to="/auth"
                  className="inline-flex items-center rounded-xl border border-[#E5E1D8] bg-white px-5 py-3 text-sm font-semibold text-[#141619] transition hover:border-[#141619]/40"
                >
                  Sign in
                </Link>
              )}
            </div>

            <form onSubmit={handleJoin} className="mt-10 max-w-md">
              <label className="block font-mono text-[11px] uppercase tracking-widest text-[#5B616A]">
                Join a live poll
              </label>
              <div className="mt-2 flex items-center gap-2 rounded-xl border border-[#E5E1D8] bg-white p-1.5 shadow-2xs focus-within:border-[#2563EB]">
                <input
                  type="text"
                  value={joinInput}
                  onChange={(e) => {
                    setJoinInput(e.target.value);
                    if (joinError) setJoinError('');
                  }}
                  placeholder="Enter poll code (e.g. k7m2p9) or paste URL"
                  className="w-full bg-transparent px-3 py-2 text-sm text-[#141619] placeholder:text-[#5B616A]/60 focus:outline-none"
                />
                <button
                  type="submit"
                  className="shrink-0 rounded-lg bg-[#2563EB] px-4 py-2 text-sm font-semibold text-white transition hover:bg-[#1D4ED8]"
                >
                  Join
                </button>
              </div>
              {joinError && <p className="mt-1.5 text-xs text-[#DC2626]">{joinError}</p>}
            </form>
          </div>

          <div className="lg:col-span-5">
            <div className="rounded-2xl border border-[#E5E1D8] bg-white p-6 shadow-xl shadow-[#141619]/5">
              <div className="flex items-center justify-between border-b border-[#E5E1D8] pb-4">
                <span className="inline-flex items-center gap-1.5 font-mono text-xs font-medium text-[#059669]">
                  <span className="h-2 w-2 rounded-full bg-[#059669] live-dot" />
                  LIVE PREVIEW
                </span>
                <span className="font-mono text-xs text-[#5B616A] tnum">42 watching • 38 votes</span>
              </div>

              <h2 className="mt-4 font-serif text-2xl leading-snug text-[#141619]">
                Which part of the live demo matters most to you?
              </h2>

              <div className="mt-5 space-y-2.5">
                {[
                  { label: 'Instant QR Stage Mode', pct: 48, color: '#2563EB' },
                  { label: 'Zero-latency Redis Updates', pct: 34, color: '#059669' },
                  { label: 'Blind Mode Reveal Control', pct: 18, color: '#D97706' },
                ].map((item, i) => (
                  <div
                    key={item.label}
                    className="relative overflow-hidden rounded-xl border border-[#E5E1D8] px-3.5 py-3"
                  >
                    <div
                      className="pointer-events-none absolute inset-y-0 left-0"
                      style={{ width: `${item.pct}%`, backgroundColor: item.color, opacity: 0.14 }}
                    />
                    <div className="relative flex items-center justify-between text-sm">
                      <span className="font-medium text-[#141619]">
                        <span className="mr-2 font-mono text-xs text-[#5B616A]">
                          {String.fromCharCode(65 + i)}
                        </span>
                        {item.label}
                      </span>
                      <span className="font-mono text-xs font-semibold text-[#141619] tnum">
                        {item.pct}%
                      </span>
                    </div>
                  </div>
                ))}
              </div>

              <div className="mt-5 grid grid-cols-3 gap-2 border-t border-[#E5E1D8] pt-4 text-center">
                <div className="rounded-lg bg-[#FAF8F4] px-2 py-2">
                  <QrCode className="mx-auto h-4 w-4 text-[#2563EB]" />
                  <p className="mt-1 text-[11px] font-medium text-[#141619]">QR Stage</p>
                </div>
                <div className="rounded-lg bg-[#FAF8F4] px-2 py-2">
                  <EyeOff className="mx-auto h-4 w-4 text-[#D97706]" />
                  <p className="mt-1 text-[11px] font-medium text-[#141619]">Blind Reveal</p>
                </div>
                <div className="rounded-lg bg-[#FAF8F4] px-2 py-2">
                  <ShieldCheck className="mx-auto h-4 w-4 text-[#059669]" />
                  <p className="mt-1 text-[11px] font-medium text-[#141619]">1-Vote Guard</p>
                </div>
              </div>
            </div>
          </div>
        </div>

        <section className="mt-16 grid gap-4 sm:grid-cols-3">
          {[
            {
              icon: QrCode,
              title: 'Presenter Stage & QR Share',
              desc: 'Flip any poll into a crisp full-screen stage view with a scannable QR code and live audience telemetry.',
            },
            {
              icon: Lock,
              title: 'Live Lock & Blind Reveal',
              desc: 'Keep results hidden to prevent bandwagon bias, then reveal them or lock voting across all screens instantly.',
            },
            {
              icon: Zap,
              title: 'Atomic Redis + Anti-Spam',
              desc: 'Lua-atomic vote increments, Pub/Sub streaming, and signed voter tokens block duplicate spam with zero voter login.',
            },
          ].map((card) => (
            <div
              key={card.title}
              className="rounded-2xl border border-[#E5E1D8] bg-white p-5 transition hover:border-[#141619]/25"
            >
              <card.icon className="h-5 w-5 text-[#2563EB]" />
              <h3 className="mt-3 text-base font-semibold text-[#141619]">{card.title}</h3>
              <p className="mt-1.5 text-sm leading-relaxed text-[#5B616A]">{card.desc}</p>
            </div>
          ))}
        </section>
      </div>
    </main>
  );
}

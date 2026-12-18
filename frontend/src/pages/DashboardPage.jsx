import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  Check,
  Copy,
  ExternalLink,
  Eye,
  EyeOff,
  Loader2,
  Lock,
  Maximize2,
  Plus,
  QrCode,
  Trash2,
  Unlock,
  Users,
} from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { pollsApi } from '../lib/api';
import ShareModal from '../components/ShareModal';

export default function DashboardPage() {
  const { user, loading: authLoading } = useAuth();
  const navigate = useNavigate();

  const [polls, setPolls] = useState([]);
  const [loadingPolls, setLoadingPolls] = useState(true);
  const [listError, setListError] = useState('');

  // Create form state
  const [question, setQuestion] = useState('');
  const [options, setOptions] = useState(['', '']);
  const [isBlind, setIsBlind] = useState(false);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState('');

  // UI helpers
  const [sharePoll, setSharePoll] = useState(null);
  const [copiedCode, setCopiedCode] = useState('');
  const [confirmDeleteCode, setConfirmDeleteCode] = useState('');
  const [busyCode, setBusyCode] = useState('');

  useEffect(() => {
    if (!authLoading && !user) {
      navigate('/auth', { replace: true, state: { from: '/dashboard' } });
    }
  }, [authLoading, user, navigate]);

  const fetchPolls = useCallback(async () => {
    try {
      const data = await pollsApi.listMine();
      setPolls(data.polls || []);
      setListError('');
    } catch (err) {
      setListError(err.message || 'Failed to load polls');
    } finally {
      setLoadingPolls(false);
    }
  }, []);

  useEffect(() => {
    if (user) {
      fetchPolls();
    }
  }, [user, fetchPolls]);

  const handleOptionChange = (idx, value) => {
    setOptions((prev) => prev.map((item, i) => (i === idx ? value : item)));
  };

  const addOption = () => {
    if (options.length < 8) {
      setOptions((prev) => [...prev, '']);
    }
  };

  const removeOption = (idx) => {
    if (options.length > 2) {
      setOptions((prev) => prev.filter((_, i) => i !== idx));
    }
  };

  const handleCreate = async (e) => {
    e.preventDefault();
    setCreateError('');

    const q = question.trim();
    const cleaned = options.map((o) => o.trim()).filter(Boolean);

    if (q.length < 5) {
      setCreateError('Question must be at least 5 characters');
      return;
    }
    if (cleaned.length < 2) {
      setCreateError('Provide at least 2 non-empty options');
      return;
    }
    const lowerSet = new Set(cleaned.map((o) => o.toLowerCase()));
    if (lowerSet.size !== cleaned.length) {
      setCreateError('Options must be unique');
      return;
    }

    setCreating(true);
    try {
      const data = await pollsApi.create({ question: q, options: cleaned, isBlind });
      setPolls((prev) => [data.poll, ...prev]);
      setQuestion('');
      setOptions(['', '']);
      setIsBlind(false);
      setSharePoll(data.poll);
    } catch (err) {
      setCreateError(err.message || 'Could not create poll');
    } finally {
      setCreating(false);
    }
  };

  const handleToggleLock = async (poll) => {
    setBusyCode(poll.shortCode);
    try {
      const data = await pollsApi.updateControls(poll.shortCode, { isLocked: !poll.isLocked });
      setPolls((prev) => prev.map((p) => (p.shortCode === poll.shortCode ? data.poll : p)));
    } catch (err) {
      setListError(err.message);
    } finally {
      setBusyCode('');
    }
  };

  const handleReveal = async (poll) => {
    setBusyCode(poll.shortCode);
    try {
      const data = await pollsApi.updateControls(poll.shortCode, { resultsRevealed: true });
      setPolls((prev) => prev.map((p) => (p.shortCode === poll.shortCode ? data.poll : p)));
    } catch (err) {
      setListError(err.message);
    } finally {
      setBusyCode('');
    }
  };

  const handleDelete = async (code) => {
    setBusyCode(code);
    try {
      await pollsApi.remove(code);
      setPolls((prev) => prev.filter((p) => p.shortCode !== code));
      setConfirmDeleteCode('');
    } catch (err) {
      setListError(err.message);
    } finally {
      setBusyCode('');
    }
  };

  const copyShareLink = async (code) => {
    try {
      await navigator.clipboard.writeText(`${window.location.origin}/p/${code}`);
      setCopiedCode(code);
      setTimeout(() => setCopiedCode(''), 1600);
    } catch {
      // Ignore clipboard failures.
    }
  };

  if (authLoading) {
    return (
      <div className="flex min-h-[60vh] items-center justify-center">
        <Loader2 className="h-6 w-6 animate-spin text-[#5B616A]" />
      </div>
    );
  }

  return (
    <main className="editorial-grid min-h-[calc(100vh-4rem)] py-8">
      <div className="mx-auto max-w-6xl px-4 sm:px-6">
        <div className="flex flex-wrap items-end justify-between gap-4 border-b border-[#E5E1D8] pb-6">
          <div>
            <p className="font-mono text-xs uppercase tracking-widest text-[#2563EB]">
              Creator Studio
            </p>
            <h1 className="mt-1 font-serif text-4xl text-[#141619]">Your Live Polls</h1>
          </div>
          <p className="text-sm text-[#5B616A]">
            Signed in as <span className="font-semibold text-[#141619]">{user?.name}</span>
          </p>
        </div>

        <div className="mt-8 grid gap-8 lg:grid-cols-12">
          {/* Left: Create Poll Studio */}
          <section className="lg:col-span-5">
            <form
              onSubmit={handleCreate}
              className="rounded-2xl border border-[#E5E1D8] bg-white p-6 shadow-sm"
            >
              <h2 className="font-serif text-2xl text-[#141619]">Create a new poll</h2>
              <p className="mt-1 text-xs text-[#5B616A]">
                Share instantly via link or launch QR Stage Mode.
              </p>

              {createError && (
                <div className="mt-4 rounded-xl border border-[#DC2626]/20 bg-[#DC2626]/5 px-3 py-2 text-xs text-[#DC2626]">
                  {createError}
                </div>
              )}

              <div className="mt-5">
                <div className="flex items-center justify-between">
                  <label className="text-xs font-semibold text-[#141619]">Question</label>
                  <span className="font-mono text-[11px] text-[#5B616A] tnum">
                    {question.length}/240
                  </span>
                </div>
                <textarea
                  rows={3}
                  maxLength={240}
                  value={question}
                  onChange={(e) => setQuestion(e.target.value)}
                  placeholder="What should we build next in our sprint?"
                  className="mt-1.5 w-full resize-none rounded-xl border border-[#E5E1D8] bg-[#FAF8F4] px-3.5 py-2.5 text-sm text-[#141619] focus:border-[#2563EB] focus:bg-white focus:outline-none"
                />
              </div>

              <div className="mt-4 space-y-2.5">
                <div className="flex items-center justify-between">
                  <label className="text-xs font-semibold text-[#141619]">
                    Answer Options ({options.length}/8)
                  </label>
                  {options.length < 8 && (
                    <button
                      type="button"
                      onClick={addOption}
                      className="inline-flex items-center gap-1 text-xs font-semibold text-[#2563EB] hover:underline"
                    >
                      <Plus className="h-3.5 w-3.5" />
                      Add option
                    </button>
                  )}
                </div>

                {options.map((opt, idx) => (
                  <div key={idx} className="flex items-center gap-2">
                    <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[#F1EEE7] font-mono text-xs font-semibold text-[#5B616A]">
                      {String.fromCharCode(65 + idx)}
                    </span>
                    <input
                      type="text"
                      maxLength={100}
                      value={opt}
                      onChange={(e) => handleOptionChange(idx, e.target.value)}
                      placeholder={`Option ${idx + 1}`}
                      className="w-full rounded-xl border border-[#E5E1D8] bg-[#FAF8F4] px-3 py-2 text-sm text-[#141619] focus:border-[#2563EB] focus:bg-white focus:outline-none"
                    />
                    {options.length > 2 && (
                      <button
                        type="button"
                        onClick={() => removeOption(idx)}
                        className="rounded-lg p-2 text-[#5B616A] transition hover:bg-[#DC2626]/10 hover:text-[#DC2626]"
                        aria-label={`Remove option ${idx + 1}`}
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    )}
                  </div>
                ))}
              </div>

              <label className="mt-5 flex cursor-pointer items-start gap-3 rounded-xl border border-[#E5E1D8] bg-[#FAF8F4] p-3.5 transition hover:border-[#141619]/30">
                <input
                  type="checkbox"
                  checked={isBlind}
                  onChange={(e) => setIsBlind(e.target.checked)}
                  className="mt-0.5 h-4 w-4 rounded accent-[#2563EB]"
                />
                <div>
                  <div className="flex items-center gap-1.5 text-sm font-semibold text-[#141619]">
                    <EyeOff className="h-4 w-4 text-[#D97706]" />
                    <span>Blind Mode (Reveal later)</span>
                  </div>
                  <p className="mt-0.5 text-xs leading-relaxed text-[#5B616A]">
                    Voters see the live total count, while option percentages stay hidden until you
                    click Reveal.
                  </p>
                </div>
              </label>

              <button
                type="submit"
                disabled={creating}
                className="mt-5 flex w-full items-center justify-center gap-2 rounded-xl bg-[#141619] px-4 py-3 text-sm font-semibold text-white transition hover:bg-[#2563EB] disabled:opacity-60"
              >
                {creating ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <>
                    <Plus className="h-4 w-4" />
                    <span>Launch Live Poll</span>
                  </>
                )}
              </button>
            </form>
          </section>

          {/* Right: Polls List */}
          <section className="lg:col-span-7">
            {listError && (
              <div className="mb-4 rounded-xl border border-[#DC2626]/20 bg-[#DC2626]/5 px-4 py-3 text-sm text-[#DC2626]">
                {listError}
              </div>
            )}

            {loadingPolls ? (
              <div className="flex min-h-[260px] items-center justify-center rounded-2xl border border-[#E5E1D8] bg-white">
                <Loader2 className="h-6 w-6 animate-spin text-[#5B616A]" />
              </div>
            ) : polls.length === 0 ? (
              <div className="rounded-2xl border border-dashed border-[#D1CCC0] bg-white/70 p-10 text-center">
                <p className="font-serif text-2xl text-[#141619]">No polls created yet</p>
                <p className="mt-1 text-sm text-[#5B616A]">
                  Create your first poll on the left to get a shareable link and QR code.
                </p>
              </div>
            ) : (
              <div className="space-y-4">
                {polls.map((poll) => {
                  const isBusy = busyCode === poll.shortCode;
                  return (
                    <article
                      key={poll.id}
                      className="rounded-2xl border border-[#E5E1D8] bg-white p-5 transition hover:border-[#141619]/25"
                    >
                      <div className="flex flex-wrap items-start justify-between gap-3">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="rounded-md bg-[#F1EEE7] px-2.5 py-1 font-mono text-xs font-semibold text-[#141619]">
                            /p/{poll.shortCode}
                          </span>

                          {poll.isLocked ? (
                            <span className="inline-flex items-center gap-1 rounded-full bg-[#DC2626]/10 px-2.5 py-0.5 text-xs font-semibold text-[#DC2626]">
                              <Lock className="h-3 w-3" />
                              Locked
                            </span>
                          ) : (
                            <span className="inline-flex items-center gap-1.5 rounded-full bg-[#059669]/10 px-2.5 py-0.5 text-xs font-semibold text-[#059669]">
                              <span className="h-1.5 w-1.5 rounded-full bg-[#059669] live-dot" />
                              Live
                            </span>
                          )}

                          {poll.resultsHidden && (
                            <span className="inline-flex items-center gap-1 rounded-full bg-[#D97706]/10 px-2.5 py-0.5 text-xs font-semibold text-[#D97706]">
                              <EyeOff className="h-3 w-3" />
                              Blind (Hidden)
                            </span>
                          )}
                        </div>

                        <div className="flex items-center gap-3 font-mono text-xs text-[#5B616A] tnum">
                          <span className="inline-flex items-center gap-1">
                            <Users className="h-3.5 w-3.5" />
                            {poll.viewerCount} watching
                          </span>
                          <span className="font-semibold text-[#141619]">
                            {poll.totalVotes} {poll.totalVotes === 1 ? 'vote' : 'votes'}
                          </span>
                        </div>
                      </div>

                      <h3 className="mt-3 font-serif text-2xl leading-snug text-[#141619]">
                        {poll.question}
                      </h3>

                      <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-[#E5E1D8] pt-4">
                        <Link
                          to={`/p/${poll.shortCode}`}
                          className="inline-flex items-center gap-1.5 rounded-lg bg-[#141619] px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#2563EB]"
                        >
                          <ExternalLink className="h-3.5 w-3.5" />
                          <span>Open</span>
                        </Link>

                        <Link
                          to={`/p/${poll.shortCode}?stage=1`}
                          className="inline-flex items-center gap-1.5 rounded-lg border border-[#E5E1D8] bg-[#FAF8F4] px-3 py-1.5 text-xs font-semibold text-[#141619] transition hover:border-[#141619]/40"
                        >
                          <Maximize2 className="h-3.5 w-3.5" />
                          <span>Stage Mode</span>
                        </Link>

                        <button
                          type="button"
                          onClick={() => setSharePoll(poll)}
                          className="inline-flex items-center gap-1.5 rounded-lg border border-[#E5E1D8] bg-white px-3 py-1.5 text-xs font-semibold text-[#141619] transition hover:border-[#141619]/40"
                        >
                          <QrCode className="h-3.5 w-3.5" />
                          <span>QR</span>
                        </button>

                        <button
                          type="button"
                          onClick={() => copyShareLink(poll.shortCode)}
                          className="inline-flex items-center gap-1.5 rounded-lg border border-[#E5E1D8] bg-white px-3 py-1.5 text-xs font-semibold text-[#141619] transition hover:border-[#141619]/40"
                        >
                          {copiedCode === poll.shortCode ? (
                            <Check className="h-3.5 w-3.5 text-[#059669]" />
                          ) : (
                            <Copy className="h-3.5 w-3.5" />
                          )}
                          <span>{copiedCode === poll.shortCode ? 'Copied' : 'Copy Link'}</span>
                        </button>

                        <button
                          type="button"
                          disabled={isBusy}
                          onClick={() => handleToggleLock(poll)}
                          className="inline-flex items-center gap-1.5 rounded-lg border border-[#E5E1D8] bg-white px-3 py-1.5 text-xs font-semibold text-[#141619] transition hover:border-[#141619]/40 disabled:opacity-50"
                        >
                          {poll.isLocked ? (
                            <>
                              <Unlock className="h-3.5 w-3.5" />
                              <span>Unlock</span>
                            </>
                          ) : (
                            <>
                              <Lock className="h-3.5 w-3.5" />
                              <span>Lock</span>
                            </>
                          )}
                        </button>

                        {poll.resultsHidden && (
                          <button
                            type="button"
                            disabled={isBusy}
                            onClick={() => handleReveal(poll)}
                            className="inline-flex items-center gap-1.5 rounded-lg bg-[#D97706] px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#B45309] disabled:opacity-50"
                          >
                            <Eye className="h-3.5 w-3.5" />
                            <span>Reveal Results</span>
                          </button>
                        )}

                        <div className="ml-auto">
                          {confirmDeleteCode === poll.shortCode ? (
                            <div className="flex items-center gap-1.5">
                              <button
                                type="button"
                                disabled={isBusy}
                                onClick={() => handleDelete(poll.shortCode)}
                                className="rounded-lg bg-[#DC2626] px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-[#B91C1C]"
                              >
                                Confirm
                              </button>
                              <button
                                type="button"
                                onClick={() => setConfirmDeleteCode('')}
                                className="rounded-lg px-2 py-1.5 text-xs text-[#5B616A] hover:bg-[#F1EEE7]"
                              >
                                Cancel
                              </button>
                            </div>
                          ) : (
                            <button
                              type="button"
                              onClick={() => setConfirmDeleteCode(poll.shortCode)}
                              className="rounded-lg p-1.5 text-[#5B616A] transition hover:bg-[#DC2626]/10 hover:text-[#DC2626]"
                              aria-label="Delete poll"
                            >
                              <Trash2 className="h-4 w-4" />
                            </button>
                          )}
                        </div>
                      </div>
                    </article>
                  );
                })}
              </div>
            )}
          </section>
        </div>
      </div>

      <ShareModal
        poll={sharePoll}
        onClose={() => setSharePoll(null)}
        onEnterStage={() => sharePoll && navigate(`/p/${sharePoll.shortCode}?stage=1`)}
      />
    </main>
  );
}

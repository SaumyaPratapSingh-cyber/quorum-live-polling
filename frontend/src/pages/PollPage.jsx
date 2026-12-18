import { useCallback, useEffect, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import {
  ArrowLeft,
  Check,
  Copy,
  Eye,
  EyeOff,
  Loader2,
  Lock,
  Maximize2,
  Minimize2,
  QrCode,
  Radio,
  Unlock,
  Users,
} from 'lucide-react';
import { QRCodeSVG } from 'qrcode.react';
import { pollsApi } from '../lib/api';
import { subscribeToPollStream } from '../lib/sse';
import PollResultsBars from '../components/PollResultsBars';
import ShareModal from '../components/ShareModal';

export default function PollPage() {
  const { code } = useParams();
  const [searchParams, setSearchParams] = useSearchParams();
  const isStage = searchParams.get('stage') === '1';

  const [poll, setPoll] = useState(null);
  const [loading, setLoading] = useState(true);
  const [notFound, setNotFound] = useState(false);
  const [deletedLive, setDeletedLive] = useState(false);
  const [loadError, setLoadError] = useState('');

  const [selectedOptionId, setSelectedOptionId] = useState('');
  const [submittingVote, setSubmittingVote] = useState(false);
  const [voteError, setVoteError] = useState('');

  const [streamStatus, setStreamStatus] = useState('connecting');
  const [showShare, setShowShare] = useState(false);
  const [copiedLink, setCopiedLink] = useState(false);
  const [controlBusy, setControlBusy] = useState(false);

  const loadInitialPoll = useCallback(async () => {
    setLoading(true);
    setNotFound(false);
    setLoadError('');
    try {
      const data = await pollsApi.getByCode(code);
      setPoll((prev) =>
        prev
          ? {
              ...data.poll,
              viewerCount: Math.max(data.poll.viewerCount || 0, prev.viewerCount || 0),
              totalVotes: Math.max(data.poll.totalVotes || 0, prev.totalVotes || 0),
            }
          : data.poll
      );
    } catch (err) {
      if (err.status === 404) {
        setNotFound(true);
      } else {
        setLoadError(err.message || 'Could not load poll');
      }
    } finally {
      setLoading(false);
    }
  }, [code]);

  useEffect(() => {
    loadInitialPoll();
  }, [loadInitialPoll]);

  // Subscribe to Redis Pub/Sub -> SSE updates
  useEffect(() => {
    if (!code || notFound) return undefined;

    const unsubscribe = subscribeToPollStream(code, {
      onStatus: setStreamStatus,
      onEvent: ({ data }) => {
        if (!data) return;

        if (data.type === 'poll_deleted') {
          setDeletedLive(true);
          return;
        }

        if (data.type === 'viewer_update') {
          setPoll((prev) => (prev ? { ...prev, viewerCount: data.viewerCount } : prev));
          return;
        }

        setPoll((prev) => {
          if (!prev) return prev;
          const nextCounts = data.optionCounts || null;
          const nextBlind = typeof data.isBlind === 'boolean' ? data.isBlind : prev.isBlind;
          const nextRevealed =
            typeof data.resultsRevealed === 'boolean'
              ? data.resultsRevealed
              : prev.resultsRevealed;
          const nextHidden = Boolean(data.resultsHidden) || (nextBlind && !nextRevealed);
          return {
            ...prev,
            totalVotes: typeof data.totalVotes === 'number' ? data.totalVotes : prev.totalVotes,
            viewerCount: typeof data.viewerCount === 'number' ? data.viewerCount : prev.viewerCount,
            isLocked: typeof data.isLocked === 'boolean' ? data.isLocked : prev.isLocked,
            isBlind: nextBlind,
            resultsRevealed: nextRevealed,
            resultsHidden: nextHidden,
            options: prev.options.map((opt) => ({
              ...opt,
              votes: nextCounts ? nextCounts[opt.id] ?? 0 : nextHidden ? undefined : opt.votes,
            })),
          };
        });
      },
    });

    return unsubscribe;
  }, [code, notFound]);

  const submitVote = async () => {
    if (!selectedOptionId || !poll || poll.hasVoted || poll.isLocked) return;
    setVoteError('');
    setSubmittingVote(true);

    try {
      const data = await pollsApi.vote(poll.shortCode, selectedOptionId);
      setPoll(data.poll);
      setSelectedOptionId('');
    } catch (err) {
      setVoteError(err.message || 'Could not record vote');
      if (err.status === 409 || err.status === 423) {
        // Refresh poll view so lock/hasVoted UI stays accurate.
        try {
          const fresh = await pollsApi.getByCode(poll.shortCode);
          setPoll(fresh.poll);
        } catch {
          // Ignore refresh error.
        }
      }
    } finally {
      setSubmittingVote(false);
    }
  };

  // Keyboard shortcuts 1-8 to pick options and Enter to submit vote
  useEffect(() => {
    if (!poll || poll.hasVoted || poll.isLocked || isStage) return undefined;

    const onKeyDown = (e) => {
      if (e.target.tagName === 'INPUT' || e.target.tagName === 'TEXTAREA') return;
      const num = Number(e.key);
      if (num >= 1 && num <= poll.options.length) {
        setSelectedOptionId(poll.options[num - 1].id);
      } else if (e.key === 'Enter' && selectedOptionId) {
        submitVote();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  });

  const handleControl = async (payload) => {
    if (!poll) return;
    setControlBusy(true);
    try {
      const data = await pollsApi.updateControls(poll.shortCode, payload);
      setPoll((prev) => ({
        ...data.poll,
        hasVoted: prev?.hasVoted || false,
        votedOptionId: prev?.votedOptionId || '',
      }));
    } catch (err) {
      setVoteError(err.message || 'Action failed');
    } finally {
      setControlBusy(false);
    }
  };

  const toggleStageMode = (enable) => {
    setSearchParams(enable ? { stage: '1' } : {});
  };

  const copyLink = async () => {
    try {
      await navigator.clipboard.writeText(`${window.location.origin}/p/${code}`);
      setCopiedLink(true);
      setTimeout(() => setCopiedLink(false), 1600);
    } catch {
      // Ignore clipboard failures.
    }
  };

  if (loading) {
    return (
      <div className="flex min-h-[70vh] items-center justify-center">
        <Loader2 className="h-7 w-7 animate-spin text-[#5B616A]" />
      </div>
    );
  }

  if (notFound || deletedLive) {
    return (
      <main className="editorial-grid flex min-h-[calc(100vh-4rem)] items-center justify-center px-4">
        <div className="max-w-md rounded-2xl border border-[#E5E1D8] bg-white p-8 text-center shadow-sm">
          <p className="font-mono text-xs uppercase tracking-widest text-[#DC2626]">
            {deletedLive ? 'Poll Ended' : '404 Not Found'}
          </p>
          <h1 className="mt-2 font-serif text-3xl text-[#141619]">
            {deletedLive ? 'This poll was ended by the host' : 'We couldn’t find that poll'}
          </h1>
          <p className="mt-2 text-sm text-[#5B616A]">
            {deletedLive
              ? 'The creator closed and removed this live session.'
              : 'Double-check the poll code or ask the host for a fresh link.'}
          </p>
          <Link
            to="/"
            className="mt-6 inline-flex items-center gap-2 rounded-xl bg-[#141619] px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-[#2563EB]"
          >
            <ArrowLeft className="h-4 w-4" />
            <span>Back to home</span>
          </Link>
        </div>
      </main>
    );
  }

  if (loadError || !poll) {
    return (
      <main className="flex min-h-[70vh] items-center justify-center px-4">
        <div className="rounded-2xl border border-[#E5E1D8] bg-white p-6 text-center">
          <p className="text-sm text-[#DC2626]">{loadError || 'Unable to display poll'}</p>
          <button
            type="button"
            onClick={loadInitialPoll}
            className="mt-4 rounded-xl bg-[#141619] px-4 py-2 text-xs font-semibold text-white"
          >
            Try again
          </button>
        </div>
      </main>
    );
  }

  const shareUrl = `${window.location.origin}/p/${poll.shortCode}`;
  const canVote = !poll.hasVoted && !poll.isLocked;

  // Presenter Stage Mode: full-screen dark high-contrast live display + QR code
  if (isStage) {
    return (
      <div className="fixed inset-0 z-50 flex flex-col justify-between overflow-y-auto bg-[#0F1115] p-5 text-white sm:p-8">
        {/* Top bar */}
        <div className="mx-auto flex w-full max-w-6xl flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-white text-[#0F1115] font-serif text-xl">
              Q
            </span>
            <span className="inline-flex items-center gap-2 rounded-full border border-white/15 bg-white/5 px-3 py-1 font-mono text-xs uppercase tracking-wider text-emerald-400">
              <span className="h-2 w-2 rounded-full bg-emerald-400 live-dot" />
              {streamStatus === 'live' ? 'Live Stream' : 'Syncing...'}
            </span>
            {poll.isLocked && (
              <span className="inline-flex items-center gap-1.5 rounded-full bg-red-500/20 px-3 py-1 font-mono text-xs text-red-300">
                <Lock className="h-3.5 w-3.5" />
                Locked
              </span>
            )}
            {poll.resultsHidden && (
              <span className="inline-flex items-center gap-1.5 rounded-full bg-amber-500/20 px-3 py-1 font-mono text-xs text-amber-300">
                <EyeOff className="h-3.5 w-3.5" />
                Blind Mode Active
              </span>
            )}
          </div>

          <div className="flex items-center gap-5 font-mono text-sm tnum text-white/80">
            <span className="inline-flex items-center gap-1.5">
              <Users className="h-4 w-4 text-white/60" />
              {poll.viewerCount} watching
            </span>
            <span className="rounded-lg bg-white/10 px-3 py-1 font-semibold text-white">
              {poll.totalVotes} {poll.totalVotes === 1 ? 'vote' : 'votes'}
            </span>
          </div>
        </div>

        {/* Center Stage Grid */}
        <div className="mx-auto my-4 grid w-full max-w-6xl items-center gap-8 md:grid-cols-12">
          {/* Left: Giant QR Card */}
          <div className="flex flex-col items-center rounded-3xl border border-white/15 bg-white/[0.04] p-5 text-center md:col-span-4">
            <div className="rounded-2xl bg-white p-3.5 shadow-2xl">
              <QRCodeSVG value={shareUrl} size={184} bgColor="#FFFFFF" fgColor="#141619" level="M" />
            </div>
            <p className="mt-4 font-mono text-xs uppercase tracking-widest text-white/60">
              Scan to vote live
            </p>
            <p className="mt-1.5 rounded-xl bg-white/10 px-4 py-1.5 font-mono text-base font-semibold tracking-wider text-white">
              /p/{poll.shortCode}
            </p>
            <button
              type="button"
              onClick={copyLink}
              className="mt-2.5 inline-flex max-w-full items-center gap-1.5 truncate text-xs text-white/70 hover:text-white"
            >
              {copiedLink ? <Check className="h-3.5 w-3.5 shrink-0 text-emerald-400" /> : <Copy className="h-3.5 w-3.5 shrink-0" />}
              <span className="truncate">{copiedLink ? 'Link copied' : shareUrl}</span>
            </button>
          </div>

          {/* Right: Question & Animated Live Results */}
          <div className="md:col-span-8">
            <h1 className="font-serif text-3xl leading-tight text-white sm:text-4xl lg:text-5xl">
              {poll.question}
            </h1>

            {poll.resultsHidden && (
              <div className="mt-4 inline-flex items-center gap-2 rounded-xl border border-amber-400/30 bg-amber-400/10 px-4 py-2 text-sm text-amber-200">
                <EyeOff className="h-4 w-4 shrink-0" />
                <span>
                  Results are hidden while voting is in progress —{' '}
                  <strong className="tnum">{poll.totalVotes}</strong> votes received so far.
                </span>
              </div>
            )}

            <div className="mt-5">
              <PollResultsBars poll={poll} canVote={false} theme="stage" />
            </div>
          </div>
        </div>

        {/* Bottom Host Controls */}
        <div className="mx-auto flex w-full max-w-6xl flex-wrap items-center justify-between gap-3 border-t border-white/10 pt-4">
          <div className="flex flex-wrap items-center gap-2.5">
            {poll.isOwner && (
              <>
                <button
                  type="button"
                  disabled={controlBusy}
                  onClick={() => handleControl({ isLocked: !poll.isLocked })}
                  className="inline-flex items-center gap-2 rounded-xl border border-white/20 bg-white/10 px-4 py-2 text-sm font-medium text-white transition hover:bg-white/20 disabled:opacity-50"
                >
                  {poll.isLocked ? <Unlock className="h-4 w-4" /> : <Lock className="h-4 w-4" />}
                  <span>{poll.isLocked ? 'Unlock Voting' : 'Lock Voting'}</span>
                </button>

                {poll.resultsHidden && (
                  <button
                    type="button"
                    disabled={controlBusy}
                    onClick={() => handleControl({ resultsRevealed: true })}
                    className="inline-flex items-center gap-2 rounded-xl bg-amber-500 px-4 py-2 text-sm font-semibold text-[#0F1115] transition hover:bg-amber-400 disabled:opacity-50"
                  >
                    <Eye className="h-4 w-4" />
                    <span>Reveal Results Now</span>
                  </button>
                )}
              </>
            )}
          </div>

          <button
            type="button"
            onClick={() => toggleStageMode(false)}
            className="inline-flex items-center gap-2 rounded-xl border border-white/20 bg-white/5 px-4 py-2 text-sm font-medium text-white transition hover:bg-white/15"
          >
            <Minimize2 className="h-4 w-4" />
            <span>Exit Stage Mode</span>
          </button>
        </div>
      </div>
    );
  }

  // Standard Editorial Poll & Voting View
  return (
    <main className="editorial-grid min-h-[calc(100vh-4rem)] py-8 sm:py-12">
      <div className="mx-auto max-w-2xl px-4">
        {/* Live Telemetry Bar */}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <span className="inline-flex items-center gap-1.5 rounded-full border border-[#E5E1D8] bg-white px-3 py-1 font-mono text-xs font-medium text-[#141619]">
              <Radio
                className={`h-3.5 w-3.5 ${
                  streamStatus === 'live' ? 'text-[#059669]' : 'text-[#D97706]'
                }`}
              />
              {streamStatus === 'live' ? 'LIVE' : 'SYNCING'}
            </span>
            <span className="rounded-full bg-[#F1EEE7] px-3 py-1 font-mono text-xs text-[#5B616A]">
              /p/{poll.shortCode}
            </span>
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

        {/* Main Poll Card */}
        <section className="mt-4 rounded-2xl border border-[#E5E1D8] bg-white p-6 shadow-xl shadow-[#141619]/5 sm:p-8">
          <div className="flex flex-wrap items-center gap-2">
            {poll.isLocked && (
              <span className="inline-flex items-center gap-1 rounded-full bg-[#DC2626]/10 px-2.5 py-0.5 text-xs font-semibold text-[#DC2626]">
                <Lock className="h-3 w-3" />
                Voting Closed
              </span>
            )}
            {poll.resultsHidden && (
              <span className="inline-flex items-center gap-1 rounded-full bg-[#D97706]/10 px-2.5 py-0.5 text-xs font-semibold text-[#D97706]">
                <EyeOff className="h-3 w-3" />
                {poll.isOwner ? 'Host Preview (Hidden from audience)' : 'Blind Mode — Results Hidden'}
              </span>
            )}
          </div>

          <h1 className="mt-3 font-serif text-3xl leading-tight text-[#141619] sm:text-4xl">
            {poll.question}
          </h1>

          {voteError && (
            <div className="mt-4 rounded-xl border border-[#DC2626]/20 bg-[#DC2626]/5 px-3.5 py-2.5 text-sm text-[#DC2626]">
              {voteError}
            </div>
          )}

          <div className="mt-6">
            <PollResultsBars
              poll={poll}
              selectedOptionId={selectedOptionId}
              onSelect={setSelectedOptionId}
              canVote={canVote}
              submitting={submittingVote}
            />
          </div>

          {canVote ? (
            <div className="mt-6 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
              <p className="text-xs text-[#5B616A]">
                Pick an option and submit — one vote per device.
              </p>
              <button
                type="button"
                disabled={!selectedOptionId || submittingVote}
                onClick={submitVote}
                className="inline-flex items-center justify-center gap-2 rounded-xl bg-[#141619] px-6 py-3 text-sm font-semibold text-white transition hover:bg-[#2563EB] disabled:cursor-not-allowed disabled:opacity-45"
              >
                {submittingVote ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <>
                    <Check className="h-4 w-4" />
                    <span>Cast Vote</span>
                  </>
                )}
              </button>
            </div>
          ) : (
            <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-[#E5E1D8] pt-4 text-xs text-[#5B616A]">
              <span>
                {poll.hasVoted
                  ? poll.resultsHidden && !poll.isOwner
                    ? 'Vote recorded! Waiting for the host to reveal results.'
                    : 'Your vote is in — results above update live with zero refresh.'
                  : 'Voting is closed by the host.'}
              </span>
              <button
                type="button"
                onClick={() => setShowShare(true)}
                className="inline-flex items-center gap-1.5 font-semibold text-[#141619] hover:text-[#2563EB]"
              >
                <QrCode className="h-3.5 w-3.5" />
                <span>Share QR</span>
              </button>
            </div>
          )}
        </section>

        {/* Host Control Bar (only visible to authenticated creator) */}
        {poll.isOwner && (
          <section className="mt-4 rounded-2xl border border-[#E5E1D8] bg-white p-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <span className="font-mono text-xs uppercase tracking-wider text-[#5B616A]">
                Host Controls
              </span>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => setShowShare(true)}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-[#E5E1D8] bg-[#FAF8F4] px-3 py-1.5 text-xs font-semibold text-[#141619] transition hover:border-[#141619]/40"
                >
                  <QrCode className="h-3.5 w-3.5" />
                  <span>QR &amp; Link</span>
                </button>

                <button
                  type="button"
                  onClick={() => toggleStageMode(true)}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-[#141619] px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#2563EB]"
                >
                  <Maximize2 className="h-3.5 w-3.5" />
                  <span>Stage Mode</span>
                </button>

                <button
                  type="button"
                  disabled={controlBusy}
                  onClick={() => handleControl({ isLocked: !poll.isLocked })}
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
                    disabled={controlBusy}
                    onClick={() => handleControl({ resultsRevealed: true })}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-[#D97706] px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#B45309] disabled:opacity-50"
                  >
                    <Eye className="h-3.5 w-3.5" />
                    <span>Reveal Results</span>
                  </button>
                )}
              </div>
            </div>
          </section>
        )}
      </div>

      <ShareModal
        poll={showShare ? poll : null}
        onClose={() => setShowShare(false)}
        onEnterStage={() => toggleStageMode(true)}
      />
    </main>
  );
}

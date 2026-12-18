import { Check, EyeOff } from 'lucide-react';

const OPTION_PALETTE = [
  '#2563EB', // Cobalt
  '#059669', // Emerald
  '#D97706', // Amber
  '#7C3AED', // Violet
  '#E11D48', // Rose
  '#0891B2', // Cyan
  '#4F46E5', // Indigo
  '#0D9488', // Teal
];

const LETTERS = 'ABCDEFGH';

export default function PollResultsBars({
  poll,
  selectedOptionId,
  onSelect,
  canVote,
  submitting,
  theme = 'editorial',
}) {
  const isStage = theme === 'stage';
  const totalVotes = poll.totalVotes || 0;
  const canSeeCounts = !poll.resultsHidden || (poll.isOwner && !isStage);
  const showResults = canSeeCounts && (poll.hasVoted || poll.isLocked || poll.isOwner || isStage);

  return (
    <div className={isStage ? 'space-y-4' : 'space-y-3'}>
      {poll.options.map((opt, idx) => {
        const accent = OPTION_PALETTE[idx % OPTION_PALETTE.length];
        const count = typeof opt.votes === 'number' ? opt.votes : 0;
        const pct = totalVotes > 0 ? Math.round((count / totalVotes) * 100) : 0;
        const isSelected = selectedOptionId === opt.id;
        const isMyVote = poll.votedOptionId === opt.id;

        const baseCard = isStage
          ? 'relative overflow-hidden rounded-2xl border border-white/15 bg-white/[0.04] px-5 py-4 transition'
          : `relative overflow-hidden rounded-xl border px-4 py-3.5 text-left transition ${
              canVote
                ? isSelected
                  ? 'cursor-pointer border-[#2563EB] bg-white ring-2 ring-[#2563EB]/20'
                  : 'cursor-pointer border-[#E5E1D8] bg-white hover:border-[#141619]/40'
                : isMyVote
                ? 'border-[#2563EB]/60 bg-white'
                : 'border-[#E5E1D8] bg-white'
            }`;

        const Element = canVote ? 'button' : 'div';

        return (
          <Element
            key={opt.id}
            type={canVote ? 'button' : undefined}
            disabled={canVote ? submitting : undefined}
            onClick={canVote ? () => onSelect?.(opt.id) : undefined}
            className={`${baseCard} w-full block`}
          >
            {/* Animated progress bar background when results are visible */}
            {showResults && (
              <div
                className="poll-bar-fill pointer-events-none absolute inset-y-0 left-0"
                style={{
                  width: `${pct}%`,
                  backgroundColor: accent,
                  opacity: isStage ? 0.24 : 0.12,
                }}
              />
            )}

            <div className="relative z-10 flex items-center justify-between gap-3">
              <div className="flex min-w-0 items-center gap-3">
                <span
                  className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-lg font-mono text-xs font-semibold ${
                    isStage
                      ? 'bg-white/10 text-white'
                      : isSelected || isMyVote
                      ? 'bg-[#2563EB] text-white'
                      : 'bg-[#F1EEE7] text-[#141619]'
                  }`}
                >
                  {LETTERS[idx] || idx + 1}
                </span>

                <span
                  className={`truncate font-medium ${
                    isStage ? 'text-lg sm:text-xl text-white' : 'text-base text-[#141619]'
                  }`}
                >
                  {opt.text}
                </span>

                {isMyVote && (
                  <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-[#2563EB]/10 px-2.5 py-0.5 text-xs font-semibold text-[#2563EB]">
                    <Check className="h-3.5 w-3.5" />
                    Your vote
                  </span>
                )}
              </div>

              <div className="flex shrink-0 items-center gap-3">
                {!canSeeCounts ? (
                  <span
                    className={`inline-flex items-center gap-1 font-mono text-xs ${
                      isStage ? 'text-amber-300/90' : 'text-[#D97706]'
                    }`}
                  >
                    <EyeOff className="h-3.5 w-3.5" />
                    Hidden
                  </span>
                ) : showResults ? (
                  <div className="text-right font-mono tnum">
                    <span
                      className={`font-semibold ${
                        isStage ? 'text-xl text-white' : 'text-sm text-[#141619]'
                      }`}
                    >
                      {pct}%
                    </span>
                    <span
                      className={`ml-2 text-xs ${
                        isStage ? 'text-white/60' : 'text-[#5B616A]'
                      }`}
                    >
                      ({count})
                    </span>
                  </div>
                ) : (
                  <span
                    className={`h-4 w-4 rounded-full border-2 transition ${
                      isSelected
                        ? 'border-[#2563EB] bg-[#2563EB]'
                        : 'border-[#D1CCC0] bg-transparent'
                    }`}
                  />
                )}
              </div>
            </div>
          </Element>
        );
      })}
    </div>
  );
}

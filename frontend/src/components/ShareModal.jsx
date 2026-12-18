import { useState } from 'react';
import { Check, Copy, Maximize2, X } from 'lucide-react';
import { QRCodeSVG } from 'qrcode.react';

export default function ShareModal({ poll, onClose, onEnterStage }) {
  const [copied, setCopied] = useState(false);

  if (!poll) return null;
  const shareUrl = `${window.location.origin}/p/${poll.shortCode}`;

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(shareUrl);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      // Fallback ignored if clipboard permissions are restricted.
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[#141619]/50 p-4 backdrop-blur-xs"
      onClick={onClose}
    >
      <div
        className="w-full max-w-md rounded-2xl border border-[#E5E1D8] bg-[#FAF8F4] p-6 shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-4">
          <div>
            <p className="font-mono text-xs uppercase tracking-widest text-[#5B616A]">
              Instant Audience Share
            </p>
            <h3 className="mt-1 font-serif text-2xl leading-tight text-[#141619]">
              {poll.question}
            </h3>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1.5 text-[#5B616A] transition hover:bg-[#E5E1D8]/50 hover:text-[#141619]"
            aria-label="Close share dialog"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <div className="mt-6 flex flex-col items-center rounded-xl border border-[#E5E1D8] bg-white p-6">
          <QRCodeSVG
            value={shareUrl}
            size={196}
            bgColor="#FFFFFF"
            fgColor="#141619"
            level="M"
          />
          <p className="mt-4 text-xs text-[#5B616A]">
            Scan with any phone camera to open &amp; vote instantly
          </p>
          <div className="mt-2 rounded-full bg-[#F1EEE7] px-3 py-1 font-mono text-xs font-medium text-[#141619]">
            Code: {poll.shortCode}
          </div>
        </div>

        <div className="mt-4 flex items-center gap-2 rounded-xl border border-[#E5E1D8] bg-white p-2">
          <input
            type="text"
            readOnly
            value={shareUrl}
            className="w-full bg-transparent px-2 font-mono text-xs text-[#141619] focus:outline-none"
          />
          <button
            type="button"
            onClick={handleCopy}
            className="inline-flex shrink-0 items-center gap-1.5 rounded-lg bg-[#141619] px-3 py-2 text-xs font-medium text-white transition hover:bg-[#2563EB]"
          >
            {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
            <span>{copied ? 'Copied' : 'Copy'}</span>
          </button>
        </div>

        {onEnterStage && (
          <button
            type="button"
            onClick={() => {
              onClose();
              onEnterStage();
            }}
            className="mt-3 flex w-full items-center justify-center gap-2 rounded-xl border border-[#141619] bg-[#141619] px-4 py-2.5 text-sm font-medium text-white transition hover:bg-[#2563EB] hover:border-[#2563EB]"
          >
            <Maximize2 className="h-4 w-4" />
            <span>Launch Presenter Stage Mode</span>
          </button>
        )}
      </div>
    </div>
  );
}

import type { Metadata } from 'next';

export const metadata: Metadata = {
  title: 'Text FitLoop — Concierge+',
  description: 'Start a conversation with FitLoop Concierge+ by text.',
};

function smsHref(): string {
  const raw = process.env.NEXT_PUBLIC_LINQ_FROM_NUMBER ?? '';
  const digits = raw.replace(/\D/g, '');
  if (!digits) return '#';
  return `sms:+${digits}?body=${encodeURIComponent(
    "Hey! I'm really excited to upgrade my workout gear — would love your help picking the perfect FitLoop pieces for me."
  )}`;
}

export default function StartPage() {
  const href = smsHref();
  const hasNumber = href !== '#';

  return (
    <div className="min-h-screen flex flex-col items-center justify-center px-6 py-16">
      <div className="max-w-md w-full text-center space-y-8">
        <div className="space-y-2">
          <p className="text-xs font-semibold text-indigo-400 uppercase tracking-[0.2em]">FitLoop</p>
          <h1 className="text-3xl sm:text-4xl font-semibold text-white tracking-tight">
            Concierge+
          </h1>
          <p className="text-gray-400 text-base leading-relaxed">
            Premium fitness &amp; lifestyle support. Tap below to text us — we&apos;ll pick up on our line and help you get started.
          </p>
        </div>

        {hasNumber ? (
          <a
            href={href}
            className="inline-flex items-center justify-center w-full rounded-2xl bg-indigo-600 hover:bg-indigo-500 text-white font-medium py-4 px-6 text-lg shadow-lg shadow-indigo-900/40 transition-colors"
          >
            Text us to get started
          </a>
        ) : (
          <p className="text-amber-400/90 text-sm">
            Configure <code className="text-amber-300">NEXT_PUBLIC_LINQ_FROM_NUMBER</code> for the SMS button.
          </p>
        )}

        <p className="text-xs text-gray-500">
          You can also save our number and message us anytime from your phone.
        </p>
      </div>
    </div>
  );
}

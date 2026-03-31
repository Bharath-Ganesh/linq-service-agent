import type { AgentAvailability } from '@/lib/api';

/** Inline status for the Agent Inbox header (server-rendered; updates on live refresh). */
export default function AgentAvailabilityBadge({ avail }: { avail: AgentAvailability }) {
  if (!avail.persisted) {
    return (
      <span
        className="inline-flex items-center gap-1.5 text-xs font-medium px-2.5 py-1 rounded-full border border-amber-800/80 bg-amber-950/40 text-amber-200/90"
        title="Toggle is disabled until REDIS_URL is set on the API"
      >
        <span className="w-1.5 h-1.5 rounded-full bg-amber-400/80" />
        Default: {avail.available ? 'available' : 'away'} (env)
      </span>
    );
  }

  if (avail.available) {
    return (
      <span className="inline-flex items-center gap-1.5 text-xs font-semibold px-2.5 py-1 rounded-full border border-emerald-600/80 bg-emerald-950/50 text-emerald-300">
        <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.6)]" />
        Agent available
      </span>
    );
  }

  return (
    <span className="inline-flex items-center gap-1.5 text-xs font-semibold px-2.5 py-1 rounded-full border border-gray-600 bg-gray-800/80 text-gray-400">
      <span className="w-1.5 h-1.5 rounded-full bg-gray-500" />
      Away — AI only
    </span>
  );
}

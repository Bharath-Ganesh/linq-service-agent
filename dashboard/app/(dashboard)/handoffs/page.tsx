import { fetchAgentAvailability, fetchHandoffs } from '@/lib/api';
import AgentAvailabilityBadge from '@/components/AgentAvailabilityBadge';
import AgentAvailabilityToggle from '@/components/AgentAvailabilityToggle';
import HandoffCard from '@/components/HandoffCard';
import LiveRouteRefresh from '@/components/LiveRouteRefresh';

export const dynamic = 'force-dynamic';

export default async function HandoffsPage() {
  let handoffs: Awaited<ReturnType<typeof fetchHandoffs>> = [];
  let handoffsError: string | null = null;
  try {
    handoffs = await fetchHandoffs();
  } catch (e) {
    handoffsError = e instanceof Error ? e.message : 'Could not load handoffs';
  }

  const avail = await fetchAgentAvailability().catch(() => ({
    available: true,
    persisted: false,
  }));

  return (
    <div className="max-w-3xl mx-auto space-y-6">
      <LiveRouteRefresh intervalMs={4000} />
      {handoffsError && (
        <p className="text-sm text-amber-400 border border-amber-900/50 rounded-lg px-3 py-2 bg-amber-950/30">
          {handoffsError} — check API is reachable, <code className="text-amber-200/90">API_SECRET</code>, and{' '}
          <code className="text-amber-200/90">API_INTERNAL_URL</code> (dashboard → API).
        </p>
      )}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="space-y-2 min-w-0">
          <div className="flex flex-wrap items-center gap-2 sm:gap-3">
            <h1 className="text-2xl font-bold text-white">Agent Inbox</h1>
            <AgentAvailabilityBadge avail={avail} />
          </div>
          <p className="text-sm text-gray-500">
            {handoffs.length} open handoff{handoffs.length === 1 ? '' : 's'}
            <span className="text-gray-600"> · </span>
            <span className="text-[11px] text-gray-600">refreshes ~4s</span>
          </p>
        </div>
      </div>

      <AgentAvailabilityToggle
        initialAvailable={avail.available}
        initialPersisted={avail.persisted}
      />

      {handoffs.length === 0 ? (
        <div className="text-center py-16 px-4 space-y-2 rounded-2xl border border-gray-800/80 bg-gray-950/40">
          <p className="text-gray-300 text-sm font-medium">Inbox is clear</p>
          {avail.persisted && avail.available && (
            <p className="text-xs text-gray-500 max-w-md mx-auto">
              Chats that need you will appear here. Everything else is under{' '}
              <span className="text-gray-400">Leads</span>.
            </p>
          )}
          {avail.persisted && !avail.available && (
            <p className="text-xs text-amber-200/80 max-w-md mx-auto">
              You’re marked away — new requests stay with the AI until you’re back.
            </p>
          )}
          {!avail.persisted && (
            <p className="text-xs text-amber-200/70 max-w-md mx-auto">
              Set <code className="text-amber-100/90">REDIS_URL</code> on the API to remember your
              availability between restarts.
            </p>
          )}
        </div>
      ) : (
        <div className="flex flex-col gap-4">
          {handoffs.map((h) => (
            <HandoffCard key={h.id} handoff={h} />
          ))}
        </div>
      )}
    </div>
  );
}

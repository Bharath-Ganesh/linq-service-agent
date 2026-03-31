import Link from 'next/link';
import type { Lead } from '@/lib/types';
import IntentBadge from './IntentBadge';
import FunnelStageBar from './FunnelStageBar';

export default function LeadCard({ lead }: { lead: Lead }) {
  const initials = lead.name
    ? lead.name.split(' ').map((n) => n[0]).join('').slice(0, 2).toUpperCase()
    : lead.phone.slice(-4);

  const lastActiveDate = lead.lastActive
    ? new Date(lead.lastActive).toLocaleString()
    : '—';

  return (
    <Link
      href={`/leads/${lead.customerID}`}
      className="block bg-gray-900 border border-gray-800 rounded-2xl p-4 hover:border-indigo-700 hover:bg-gray-800 transition-all group"
    >
      <div className="flex items-start justify-between gap-4">
        <div className="flex items-center gap-3 min-w-0">
          <div className="w-10 h-10 rounded-full bg-indigo-900 flex items-center justify-center text-indigo-300 font-semibold text-sm flex-shrink-0">
            {initials}
          </div>
          <div className="min-w-0">
            <p className="font-medium text-sm text-gray-100 truncate">
              {lead.name || lead.phone}
            </p>
            <p className="text-xs text-gray-500 truncate">{lead.category || 'No category'}</p>
            {lead.acquisitionSource && (
              <p className="text-[10px] text-indigo-400/90 truncate mt-0.5" title="First-touch tag (NFC/QR preset or default)">
                {lead.acquisitionSource}
              </p>
            )}
          </div>
        </div>

        <div className="flex flex-col items-end gap-1.5 flex-shrink-0">
          <IntentBadge stage={lead.stage} sentiment={lead.sentiment} />
          {lead.handoffPending && (
            <span className="text-xs bg-orange-900/60 text-orange-300 px-2 py-0.5 rounded-full border border-orange-800">
              agent needed
            </span>
          )}
        </div>
      </div>

      <div className="mt-3">
        <FunnelStageBar currentStage={lead.stage} />
      </div>

      <div className="mt-2.5 flex items-center justify-between text-xs text-gray-500">
        <span>{lead.signalCount} signals</span>
        <span>last active {lastActiveDate}</span>
      </div>
    </Link>
  );
}

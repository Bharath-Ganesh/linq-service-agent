import Link from 'next/link';
import LeadCard from '@/components/LeadCard';
import { fetchLeads } from '@/lib/api';
import { LEAD_STAGE_FILTER_OPTIONS, STAGE_LABELS } from '@/lib/stages';
import type { IntentStage } from '@/lib/types';

function stageFilterLabel(s: string) {
  if (s === 'all') return 'All';
  return STAGE_LABELS[s as IntentStage] ?? s;
}

export const dynamic = 'force-dynamic';

export default async function LeadsPage({
  searchParams,
}: {
  searchParams: Promise<{ stage?: string; sentiment?: string }>;
}) {
  const params = await searchParams;
  const leads = await fetchLeads({ stage: params.stage, sentiment: params.sentiment }).catch(() => []);

  return (
    <div className="max-w-4xl mx-auto space-y-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-white">Leads</h1>
        <span className="text-sm text-gray-500">{leads.length} leads</span>
      </div>
      <p className="text-xs text-gray-500 max-w-2xl">
        Tabs filter by the lead&apos;s <span className="text-gray-400">latest intent stage</span> inferred from
        inbound messages (shopping journey: browsing → considering purchase → ready to buy;{' '}
        <span className="text-gray-400">at risk</span> = frustration/escalation signals;{' '}
        <span className="text-gray-400">retained</span> = post-purchase). Campaign tags from NFC/QR (e.g.{' '}
        <span className="text-gray-400">[Store-A]</span> at the start of the first text) show on each card when set.
      </p>

      {/* Stage filter tabs — internal ids map to friendly labels */}
      <div className="flex gap-2 flex-wrap">
        {LEAD_STAGE_FILTER_OPTIONS.map((s) => {
          const active = (params.stage ?? 'all') === s;
          return (
            <Link
              key={s}
              href={s === 'all' ? '/leads' : `/leads?stage=${s}`}
              className={`px-3 py-1 text-xs rounded-full border transition-colors ${
                active
                  ? 'bg-indigo-600 border-indigo-500 text-white'
                  : 'border-gray-700 text-gray-400 hover:border-gray-500 hover:text-gray-200'
              }`}
              title={s === 'all' ? 'Show every lead' : `Stage: ${s}`}
            >
              {stageFilterLabel(s)}
            </Link>
          );
        })}
      </div>

      {leads.length === 0 ? (
        <p className="text-sm text-gray-500">No leads found for this filter.</p>
      ) : (
        <div className="flex flex-col gap-3">
          {leads.map((lead) => (
            <LeadCard key={lead.customerID} lead={lead} />
          ))}
        </div>
      )}
    </div>
  );
}

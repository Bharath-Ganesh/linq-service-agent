import LeadCard from '@/components/LeadCard';
import LeadSummaryMetrics from '@/components/LeadSummaryMetrics';
import { fetchAnalytics, fetchLeads } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function HomePage() {
  const [analytics, leads] = await Promise.allSettled([fetchAnalytics(), fetchLeads()]);

  const summary = analytics.status === 'fulfilled' ? analytics.value : null;
  const recentLeads = (leads.status === 'fulfilled' ? leads.value : []).slice(0, 5);
  const apiError =
    analytics.status === 'rejected' || leads.status === 'rejected'
      ? 'Could not reach the FitLoop API (check API_URL / API_SECRET and that the api container is running).'
      : null;

  return (
    <div className="max-w-5xl mx-auto space-y-8">
      <div>
        <h1 className="text-2xl font-bold text-white">Lead Pipeline</h1>
        <p className="text-sm text-gray-500 mt-1">FitLoop Concierge+ — real-time customer intelligence</p>
        {apiError && (
          <p className="text-sm text-amber-400 mt-2 border border-amber-900/50 rounded-lg px-3 py-2 bg-amber-950/30">
            {apiError}
          </p>
        )}
      </div>

      <LeadSummaryMetrics
        summary={summary}
        totalAccent="text-indigo-400"
        escalationSub="auto-escalated to agent"
      />

      {/* Recent leads */}
      <div>
        <h2 className="text-sm font-semibold text-gray-400 uppercase tracking-widest mb-3">
          Recent Leads
        </h2>
        {recentLeads.length === 0 ? (
          <p className="text-sm text-gray-500">No leads yet — waiting for first message</p>
        ) : (
          <div className="flex flex-col gap-3">
            {recentLeads.map((lead) => (
              <LeadCard key={lead.customerID} lead={lead} />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

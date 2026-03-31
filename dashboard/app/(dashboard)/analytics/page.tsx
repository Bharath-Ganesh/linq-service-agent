import LeadSummaryMetrics from '@/components/LeadSummaryMetrics';
import { fetchAnalytics, fetchFunnel } from '@/lib/api';
import { STAGE_ANALYTICS_BAR_BG, STAGE_LABELS } from '@/lib/stages';
import type { IntentStage } from '@/lib/types';

export const dynamic = 'force-dynamic';

export default async function AnalyticsPage() {
  const [analyticsResult, funnelResult] = await Promise.allSettled([fetchAnalytics(), fetchFunnel()]);

  const summary = analyticsResult.status === 'fulfilled' ? analyticsResult.value : null;
  const funnel  = funnelResult.status === 'fulfilled' ? funnelResult.value : {};

  const totalSignals = Object.values(funnel).reduce((a, b) => a + b, 0) || 1;

  const apiError =
    analyticsResult.status === 'rejected' || funnelResult.status === 'rejected'
      ? 'Could not load analytics from the API (rebuild dashboard with API_INTERNAL_URL, or run `npm run dev` with the API on :8080).'
      : null;

  return (
    <div className="max-w-4xl mx-auto space-y-8">
      <h1 className="text-2xl font-bold text-white">Analytics</h1>
      {apiError && (
        <p className="text-sm text-amber-400 border border-amber-900/50 rounded-lg px-3 py-2 bg-amber-950/30">
          {apiError}
        </p>
      )}

      <LeadSummaryMetrics summary={summary} />

      {/* Funnel breakdown */}
      <div>
        <h2 className="text-sm font-semibold text-gray-400 uppercase tracking-widest mb-4">
          Intent Funnel
        </h2>
        <div className="bg-gray-900 border border-gray-800 rounded-2xl p-5 space-y-4">
          {Object.entries(funnel).sort(([, a], [, b]) => b - a).map(([stage, count]) => {
            const pct = ((count / totalSignals) * 100).toFixed(1);
            return (
              <div key={stage}>
                <div className="flex justify-between text-xs mb-1">
                  <span className="text-gray-300">{STAGE_LABELS[stage as IntentStage] ?? stage}</span>
                  <span className="text-gray-500">{count} signals ({pct}%)</span>
                </div>
                <div className="h-2 bg-gray-800 rounded-full overflow-hidden">
                  <div
                    className={`h-full rounded-full ${STAGE_ANALYTICS_BAR_BG[stage as IntentStage] ?? 'bg-indigo-600'}`}
                    style={{ width: `${pct}%` }}
                  />
                </div>
              </div>
            );
          })}
          {Object.keys(funnel).length === 0 && (
            <p className="text-sm text-gray-500 text-center py-4">No data yet</p>
          )}
        </div>
      </div>
    </div>
  );
}

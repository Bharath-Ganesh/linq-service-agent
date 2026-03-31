import type { AnalyticsSummary } from '@/lib/types';
import MetricCard from '@/components/MetricCard';

type Props = {
  summary: AnalyticsSummary | null;
  /** e.g. highlight total on overview */
  totalAccent?: string;
  escalationSub?: string;
};

export default function LeadSummaryMetrics({ summary, totalAccent, escalationSub }: Props) {
  return (
    <div className="grid grid-cols-2 md:grid-cols-3 gap-4">
      <MetricCard label="Total Leads" value={summary?.totalLeads ?? '—'} accent={totalAccent} />
      <MetricCard label="Leads Today" value={summary?.leadsToday ?? '—'} accent="text-green-400" />
      <MetricCard
        label="Escalation Rate"
        value={summary ? `${summary.escalationRate.toFixed(1)}%` : '—'}
        accent="text-orange-400"
        sub={escalationSub}
      />
    </div>
  );
}

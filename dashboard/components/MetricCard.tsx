interface MetricCardProps {
  label: string;
  value: string | number;
  sub?: string;
  accent?: string;
}

export default function MetricCard({ label, value, sub, accent = 'text-indigo-400' }: MetricCardProps) {
  return (
    <div className="bg-gray-900 border border-gray-800 rounded-2xl p-5 flex flex-col gap-1">
      <p className="text-xs text-gray-500 uppercase tracking-widest">{label}</p>
      <p className={`text-3xl font-bold ${accent}`}>{value}</p>
      {sub && <p className="text-xs text-gray-500">{sub}</p>}
    </div>
  );
}

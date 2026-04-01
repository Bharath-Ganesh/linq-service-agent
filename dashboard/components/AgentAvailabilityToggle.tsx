'use client';

import { useRouter } from 'next/navigation';
import { useEffect, useState } from 'react';

type Props = {
  initialAvailable: boolean;
  initialPersisted: boolean;
};

export default function AgentAvailabilityToggle({ initialAvailable, initialPersisted }: Props) {
  const router = useRouter();
  const [available, setAvailable] = useState(initialAvailable);
  const [persisted] = useState(initialPersisted);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [backlogNote, setBacklogNote] = useState<string | null>(null);

  useEffect(() => {
    setAvailable(initialAvailable);
  }, [initialAvailable]);

  const toggle = async () => {
    if (!persisted) {
      setError('Redis is not configured (REDIS_URL). Availability follows AGENT_AVAILABLE env only.');
      return;
    }
    setSaving(true);
    setError(null);
    setBacklogNote(null);
    try {
      const res = await fetch('/api/agent/availability', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ available: !available }),
      });
      if (!res.ok) {
        const t = await res.text();
        throw new Error(t || `HTTP ${res.status}`);
      }
      const data = (await res.json()) as { available?: boolean; riskHandoffsOpened?: number };
      if (typeof data.available === 'boolean') {
        setAvailable(data.available);
      } else {
        setAvailable(!available);
      }
      const n = data.riskHandoffsOpened;
      if (data.available && typeof n === 'number' && n > 0) {
        setBacklogNote(
          n === 1
            ? 'Opened 1 at-risk conversation in the inbox.'
            : `Opened ${n} at-risk conversations in the inbox.`,
        );
      }
      router.refresh();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to save');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="rounded-xl border border-gray-800 bg-gray-900/90 px-4 py-3 space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 flex-1">
          <p className="text-sm font-medium text-gray-100">Accept handoffs</p>
          <p className="text-xs text-gray-500 mt-0.5">
            When <span className="text-emerald-400/90">available</span>, high-frustration chats escalate
            to this inbox, and any <span className="text-gray-400">risk</span>-stage leads without a
            handoff are opened here too. When away, the AI keeps replying (no false “someone will message
            you”).
          </p>
        </div>
        <button
          type="button"
          role="switch"
          aria-checked={available}
          onClick={toggle}
          disabled={saving || !persisted}
          className={`shrink-0 rounded-xl border px-4 py-2.5 text-left min-w-[12rem] transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500 disabled:opacity-40 ${
            available
              ? 'bg-emerald-950/60 border-emerald-700 text-emerald-100'
              : 'bg-gray-800 border-gray-600 text-gray-300'
          }`}
          title={persisted ? 'Toggle availability' : 'Configure REDIS_URL'}
        >
          <span className="text-xs font-semibold uppercase tracking-wide block">
            {available ? '● Available' : '○ Away'}
          </span>
          <span className="text-[11px] text-gray-400 mt-0.5 block">
            {available ? 'Taking human escalations' : 'AI handles frustration turns'}
          </span>
        </button>
      </div>
      {!persisted && (
        <p className="text-xs text-amber-400/90 bg-amber-950/30 border border-amber-900/50 rounded-lg px-2 py-1.5">
          Set <code className="text-amber-200/90">REDIS_URL</code> on the API to save this toggle. Until
          then, use <code className="text-amber-200/90">AGENT_AVAILABLE</code> in env (default: on).
        </p>
      )}
      {backlogNote && (
        <p className="text-xs text-cyan-400/90 bg-cyan-950/25 border border-cyan-900/40 rounded-lg px-2 py-1.5">
          {backlogNote}
        </p>
      )}
      {error && <p className="text-xs text-red-400">{error}</p>}
    </div>
  );
}

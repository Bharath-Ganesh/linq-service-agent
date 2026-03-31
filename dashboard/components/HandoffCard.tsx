'use client';

import { useState } from 'react';
import { useRouter } from 'next/navigation';
import type { HandoffRow } from '@/lib/types';
import { resolveHandoff, sendAgentReply } from '@/lib/api';
import ConversationThread from '@/components/ConversationThread';

function peakBadgeClass(score: number) {
  if (score >= 0.72) return 'bg-red-950/50 text-red-300 border-red-900/80';
  if (score >= 0.5) return 'bg-amber-950/60 text-amber-200 border-amber-900/70';
  return 'bg-emerald-950/50 text-emerald-300 border-emerald-900/70';
}

function formatFirstReplySla(seconds?: number): string | null {
  if (seconds == null || seconds < 0) return null;
  const s = Math.round(seconds);
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  const rem = s % 60;
  if (m < 60) return rem === 0 ? `${m}m` : `${m}m ${rem}s`;
  const h = Math.floor(m / 60);
  const min = m % 60;
  return min === 0 ? `${h}h` : `${h}h ${min}m`;
}

export default function HandoffCard({ handoff }: { handoff: HandoffRow }) {
  const router = useRouter();
  const [message, setMessage] = useState('');
  const [sending, setSending] = useState(false);
  const [resolving, setResolving] = useState(false);

  const peak = handoff.peakScore;
  const firstReplySla = formatFirstReplySla(handoff.firstResponseSeconds);

  const handleSend = async () => {
    if (!message.trim()) return;
    setSending(true);
    try {
      await sendAgentReply(handoff.id, message);
      setMessage('');
      router.refresh();
    } catch (e) {
      alert('Failed to send: ' + e);
    } finally {
      setSending(false);
    }
  };

  const handleResolve = async () => {
    if (!confirm('Release this conversation back to the AI? The customer can get automated replies again.')) return;
    setResolving(true);
    try {
      await resolveHandoff(handoff.id);
      router.refresh();
    } catch (e) {
      alert('Failed to resolve: ' + e);
    } finally {
      setResolving(false);
    }
  };

  return (
    <div className="bg-gray-900 border border-gray-800 rounded-2xl p-5 space-y-4">
      <div className="flex items-start justify-between gap-3 flex-wrap">
        <div>
          <p className="text-sm font-semibold text-gray-100">
            {handoff.customerName || handoff.phone}
          </p>
          <p className="text-xs text-gray-500">{handoff.phone}</p>
          <p className="text-xs text-gray-500 mt-1">
            Triggered {new Date(handoff.createdAt).toLocaleString()} · {handoff.signalCount ?? 0} signals
          </p>
          {firstReplySla && (
            <p className="text-xs text-cyan-400/90 mt-1" title="Time from handoff opened to first agent message">
              First reply in {firstReplySla}
            </p>
          )}
        </div>
        <div className="flex items-center gap-2 flex-wrap justify-end">
          {typeof peak === 'number' && (
            <span
              className={`text-xs px-2.5 py-1 rounded-full border flex items-center gap-1.5 ${peakBadgeClass(peak)}`}
              title="Peak Groq negativity across this conversation’s signals (chat-level, not per message)"
            >
              <span className="w-1.5 h-1.5 rounded-full bg-current opacity-80" />
              Peak negativity {peak.toFixed(2)}
            </span>
          )}
          <span className="text-xs px-2 py-1 bg-orange-900/60 border border-orange-800 text-orange-300 rounded-full">
            {handoff.trigger}
          </span>
          <button
            type="button"
            onClick={handleResolve}
            disabled={resolving}
            className="text-xs px-3 py-1 rounded-lg border border-gray-600 text-gray-300 hover:bg-gray-800 disabled:opacity-40"
          >
            {resolving ? '…' : 'Release to AI'}
          </button>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-gray-400 border-b border-gray-800 pb-3">
        <span>
          Escalated · <span className="text-amber-400/90">AI paused</span> · waiting for agent
        </span>
      </div>

      <div>
        <p className="text-xs font-semibold text-gray-400 uppercase tracking-widest mb-2">Transcript</p>
        <div className="bg-gray-950/80 border border-gray-800 rounded-xl">
          <ConversationThread key={handoff.id} messages={handoff.messages ?? []} variant="compact" />
        </div>
      </div>

      <div className="flex gap-2">
        <input
          value={message}
          onChange={(e) => setMessage(e.target.value)}
          placeholder="Reply to customer (iMessage via Linq)…"
          className="flex-1 bg-gray-800 border border-gray-700 rounded-lg px-3 py-2 text-sm text-gray-100 placeholder-gray-500 focus:outline-none focus:border-indigo-500"
          onKeyDown={(e) => e.key === 'Enter' && !e.shiftKey && handleSend()}
        />
        <button
          type="button"
          onClick={handleSend}
          disabled={sending || !message.trim()}
          className="px-4 py-2 bg-indigo-600 hover:bg-indigo-500 disabled:opacity-40 text-white text-sm rounded-lg transition-colors"
        >
          {sending ? 'Sending…' : 'Send'}
        </button>
      </div>
    </div>
  );
}

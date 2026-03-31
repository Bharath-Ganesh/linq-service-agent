import { fetchLeadMessages } from '@/lib/api';
import type { LeadConversation } from '@/lib/types';
import ConversationThread from '@/components/ConversationThread';
import LiveRouteRefresh from '@/components/LiveRouteRefresh';
import Link from 'next/link';

const emptyConversation: LeadConversation = { messages: [] };

export const dynamic = 'force-dynamic';

export default async function LeadDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const data = await fetchLeadMessages(id).catch(() => emptyConversation);

  const sig = data.latestSignal;

  return (
    <div className="max-w-4xl mx-auto space-y-6 w-full">
      <LiveRouteRefresh intervalMs={3500} />
      <div className="flex items-center gap-3">
        <Link href="/leads" className="text-xs text-gray-500 hover:text-gray-300">
          ← Back to leads
        </Link>
      </div>

      <div>
        <h1 className="text-xl font-bold text-white">Conversation</h1>
        <p className="text-xs text-gray-500 mt-1">
          Customer ID: {id}
          <span className="text-gray-600"> · syncs every ~3s while this tab is open</span>
        </p>
        {data.acquisitionSource && (
          <p className="text-xs text-indigo-400/90 mt-1" title="First-touch campaign / touchpoint">
            Source: {data.acquisitionSource}
          </p>
        )}
      </div>

      <div className="bg-gray-900 border border-gray-800 rounded-2xl overflow-hidden min-h-0">
        {sig && (
          <div className="px-4 py-3 border-b border-gray-800 bg-gray-950/50">
            <p className="text-[10px] font-semibold text-gray-500 uppercase tracking-widest mb-2">
              Chat insight <span className="font-normal text-gray-600 normal-case">(latest inbound)</span>
            </p>
            <div className="flex flex-wrap gap-x-6 gap-y-1 text-sm text-gray-200">
              <span>
                Sentiment:{' '}
                <span className="text-indigo-300 capitalize">{sig.sentiment}</span>
              </span>
              {typeof sig.sentimentScore === 'number' && (
                <span title="Groq negativity for this chat snapshot: 0 = calm, 1 = very frustrated">
                  Negativity:{' '}
                  <span className="font-mono text-amber-200/90">{sig.sentimentScore.toFixed(2)}</span>
                </span>
              )}
              <span className="text-gray-500 text-sm">
                Stage: {sig.stage}
                {sig.category ? ` · ${sig.category}` : ''}
              </span>
              <span className="text-gray-600 text-xs">
                {new Date(sig.createdAt).toLocaleString()}
              </span>
            </div>
          </div>
        )}
        <ConversationThread key={id} variant="full" messages={data.messages ?? []} />
      </div>
    </div>
  );
}

import { SENTIMENT_DOT, STAGE_BADGE } from '@/lib/stages';
import type { IntentStage, Sentiment } from '@/lib/types';

export default function IntentBadge({ stage, sentiment }: { stage: IntentStage; sentiment: Sentiment }) {
  const cfg = STAGE_BADGE[stage] ?? STAGE_BADGE.awareness;
  return (
    <span className={`inline-flex items-center gap-1.5 text-xs px-2.5 py-1 rounded-full font-medium ${cfg.bg} ${cfg.text}`}>
      <span className={`w-1.5 h-1.5 rounded-full ${SENTIMENT_DOT[sentiment]}`} />
      {cfg.label}
    </span>
  );
}

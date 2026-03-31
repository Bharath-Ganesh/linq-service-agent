import { FUNNEL_STAGES, STAGE_ANALYTICS_BAR_BG } from '@/lib/stages';
import type { IntentStage } from '@/lib/types';

export default function FunnelStageBar({ currentStage }: { currentStage: string }) {
  const idx = FUNNEL_STAGES.indexOf(currentStage as IntentStage);
  const fill =
    STAGE_ANALYTICS_BAR_BG[currentStage as IntentStage] ?? 'bg-indigo-500';
  return (
    <div className="flex gap-1 h-1.5">
      {FUNNEL_STAGES.map((s, i) => (
        <div
          key={s}
          className={`flex-1 rounded-full transition-all ${i <= idx ? fill : 'bg-gray-800'}`}
        />
      ))}
    </div>
  );
}

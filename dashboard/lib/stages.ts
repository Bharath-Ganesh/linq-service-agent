import type { IntentStage, Sentiment } from './types';

/** Ordered stages for funnel visualization (matches lead filters except `all`). */
export const FUNNEL_STAGES: IntentStage[] = [
  'awareness',
  'consideration',
  'decision',
  'risk',
  'retention',
];

export const LEAD_STAGE_FILTER_OPTIONS = ['all', ...FUNNEL_STAGES] as const;

export const STAGE_LABELS: Record<IntentStage, string> = {
  awareness: 'Browsing',
  consideration: 'Considering',
  decision: 'Ready to buy',
  retention: 'Retained',
  risk: 'At risk',
};

/** Analytics funnel bars + FunnelStageBar progress segments */
export const STAGE_ANALYTICS_BAR_BG: Record<IntentStage, string> = {
  awareness: 'bg-gray-600',
  consideration: 'bg-blue-600',
  decision: 'bg-green-600',
  retention: 'bg-purple-600',
  // Amber (not red) — still distinct without an “alarm” look on the lead list
  risk: 'bg-amber-600',
};

/** Lead list / intent badges — pill styling */
export const STAGE_BADGE: Record<IntentStage, { label: string; bg: string; text: string }> = {
  awareness: { label: 'Browsing', bg: 'bg-gray-700', text: 'text-gray-200' },
  consideration: { label: 'Considering', bg: 'bg-blue-900', text: 'text-blue-300' },
  decision: { label: 'Ready to buy', bg: 'bg-green-900', text: 'text-green-300' },
  retention: { label: 'Retained', bg: 'bg-purple-900', text: 'text-purple-300' },
  risk: { label: 'At risk', bg: 'bg-amber-950', text: 'text-amber-200' },
};

export const SENTIMENT_DOT: Record<Sentiment, string> = {
  positive: 'bg-green-400',
  neutral: 'bg-gray-400',
  negative: 'bg-amber-400',
};

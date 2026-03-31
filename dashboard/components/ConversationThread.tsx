'use client';

import type { ConversationMessage } from '@/lib/types';
import { useLayoutEffect, useRef } from 'react';

const roleConfig = {
  user:      { side: 'justify-end',   bubble: 'bg-indigo-600 text-white rounded-br-sm',          label: null },
  // Assistant = automated (Groq / canned escalation). Must read clearly vs human agent on dark UI.
  assistant: { side: 'justify-start', bubble: 'bg-slate-800 border border-slate-600 text-slate-100 rounded-bl-sm', label: 'AI' },
  agent:     { side: 'justify-start', bubble: 'bg-amber-900 border-2 border-amber-500 text-amber-50 rounded-bl-sm shadow-sm shadow-amber-950/40', label: 'Agent' },
};

type ThreadVariant = 'default' | 'full' | 'compact';

const variantWrap: Record<ThreadVariant, string> = {
  default: 'flex flex-col gap-2 p-4 max-w-xl',
  full: 'flex flex-col gap-2 p-4 w-full max-w-none max-h-[min(72vh,640px)] overflow-y-auto overscroll-y-contain min-h-0 scroll-smooth',
  compact:
    'flex flex-col gap-1.5 p-3 w-full max-w-none max-h-80 overflow-y-auto overscroll-y-contain min-h-0 scroll-smooth',
};

const variantBubbleMax: Record<ThreadVariant, string> = {
  default: 'max-w-xs',
  full: 'max-w-[min(36rem,100%)]',
  compact: 'max-w-[min(22rem,100%)]',
};

function nearBottom(el: HTMLElement, px = 100) {
  return el.scrollHeight - el.scrollTop - el.clientHeight < px;
}

export default function ConversationThread({
  messages,
  variant = 'default',
  className = '',
  stickToBottom = true,
}: {
  messages: ConversationMessage[];
  variant?: ThreadVariant;
  className?: string;
  /** Scroll new content into view when you were already at the bottom (default). */
  stickToBottom?: boolean;
}) {
  const containerRef = useRef<HTMLDivElement>(null);
  const endRef = useRef<HTMLDivElement>(null);
  const firstPaint = useRef(true);

  useLayoutEffect(() => {
    if (!stickToBottom || !messages?.length) return;
    const el = containerRef.current;
    const end = endRef.current;
    if (!el || !end) return;

    if (firstPaint.current) {
      firstPaint.current = false;
      end.scrollIntoView({ block: 'end' });
      return;
    }

    if (nearBottom(el)) {
      end.scrollIntoView({ block: 'end', behavior: 'smooth' });
    }
  }, [messages, stickToBottom]);

  if (!messages?.length) {
    return <p className="text-sm text-gray-500 text-center py-8">No messages yet.</p>;
  }

  const wrap = variantWrap[variant];
  const bubbleMax = variantBubbleMax[variant];
  const bubbleText = variant === 'compact' ? 'text-xs leading-snug' : 'text-sm leading-snug';

  return (
    <div ref={containerRef} className={`${wrap} ${className}`.trim()}>
      {messages.map((msg, i) => {
        const cfg = roleConfig[msg.role] ?? roleConfig.assistant;
        const labelClass =
          msg.role === 'agent'
            ? 'text-amber-200'
            : msg.role === 'assistant'
              ? 'text-slate-400'
              : '';
        return (
          <div
            key={`${msg.role}-${msg.ts ?? ''}-${i}-${msg.content?.slice(0, 24)}`}
            className="flex flex-col gap-1"
          >
            <div className={`flex ${cfg.side}`}>
              <div className={`${bubbleMax} px-3.5 py-2 rounded-2xl ${bubbleText} ${cfg.bubble}`}>
                {cfg.label && (
                  <p className={`text-xs font-semibold mb-1 ${labelClass}`}>{cfg.label}</p>
                )}
                {msg.content}
                <p className="text-[10px] opacity-50 mt-1 text-right">
                  {msg.ts ? new Date(msg.ts).toLocaleTimeString() : ''}
                </p>
              </div>
            </div>
          </div>
        );
      })}
      <div ref={endRef} className="h-px w-full shrink-0" aria-hidden />
    </div>
  );
}

import type {
  AnalyticsSummary,
  HandoffRow,
  Lead,
  LeadConversation,
  Product,
} from './types';

// Server components in Docker must call the api service by name; the browser uses localhost.
const API =
  process.env.API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_API_URL ?? 'http://localhost:8080';

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API}${path}`, {
    ...init,
    cache: 'no-store',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${process.env.API_SECRET ?? ''}`,
      ...init?.headers,
    },
  });
  if (!res.ok) throw new Error(`API error: ${res.status}`);
  return res.json();
}

export const fetchLeads = (params?: Record<string, string | undefined>) => {
  const qs = new URLSearchParams(
    Object.fromEntries(
      Object.entries(params ?? {}).filter(([, v]) => v != null)
    ) as Record<string, string>
  ).toString();
  return apiFetch<Lead[]>(`/api/leads${qs ? `?${qs}` : ''}`);
};

export const fetchLeadMessages = (customerId: string) =>
  apiFetch<LeadConversation>(`/api/leads/${customerId}`);

export const fetchProducts = () => apiFetch<Product[]>('/api/products');

export const fetchProduct = (id: string) =>
  apiFetch<Product>(`/api/products/${encodeURIComponent(id)}`);

export const fetchAnalytics = () =>
  apiFetch<AnalyticsSummary>('/api/analytics/summary');

export const fetchFunnel = () =>
  apiFetch<Record<string, number>>('/api/analytics/funnel');

export const fetchHandoffs = async (): Promise<HandoffRow[]> => {
  const data = await apiFetch<HandoffRow[] | null>('/api/handoffs');
  // Go encodes a nil slice as JSON null; normalize so RSC never does .length on null.
  return Array.isArray(data) ? data : [];
};

export type AgentAvailability = {
  available: boolean;
  /** False when Redis is not configured — value comes from AGENT_AVAILABLE env only. */
  persisted: boolean;
};

export const fetchAgentAvailability = () =>
  apiFetch<AgentAvailability>('/api/agent/availability');

/** Browser-safe: proxies to Go with API_SECRET on the server. */
export const sendAgentReply = async (handoffId: string, message: string) => {
  const res = await fetch(`/api/handoffs/${encodeURIComponent(handoffId)}/reply`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ message }),
  });
  if (!res.ok) throw new Error(`API error: ${res.status}`);
  return res.json() as Promise<{ status: string }>;
};

export const resolveHandoff = async (handoffId: string) => {
  const res = await fetch(`/api/handoffs/${encodeURIComponent(handoffId)}/resolve`, {
    method: 'POST',
  });
  if (!res.ok) throw new Error(`API error: ${res.status}`);
  return res.json() as Promise<{ status: string }>;
};

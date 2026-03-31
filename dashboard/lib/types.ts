export type IntentStage =
  | 'awareness'
  | 'consideration'
  | 'decision'
  | 'retention'
  | 'risk';

export type Sentiment = 'positive' | 'neutral' | 'negative';

export interface ConversationMessage {
  role: 'user' | 'assistant' | 'agent';
  content: string;
  ts: string;
  /** Groq negativity 0–1 on user messages when available */
  sentimentScore?: number;
  sentimentLabel?: string;
}

/** Latest Groq/DB signal for this customer (shown on conversation detail). */
export interface LatestSignal {
  sentiment: string;
  sentimentScore?: number;
  createdAt: string;
  stage: string;
  category: string;
}

export interface LeadConversation {
  messages: ConversationMessage[];
  latestSignal?: LatestSignal;
  /** NFC/QR campaign tag from first message [Tag] or API default */
  acquisitionSource?: string;
}

export interface Lead {
  customerID: string;
  phone: string;
  name: string;
  signalID: string;
  stage: IntentStage;
  category: string;
  sentiment: Sentiment;
  escalated: boolean;
  products: string[];
  signalCreatedAt: string;
  signalCount: number;
  lastActive: string;
  handoffPending: boolean;
  /** Touchpoint / campaign (first message [Tag] or default) */
  acquisitionSource?: string;
}

export interface AnalyticsSummary {
  totalLeads: number;
  leadsToday: number;
  escalationRate: number;
}

export interface HandoffRow {
  id: string;
  customerId: string;
  phone: string;
  customerName: string;
  trigger: string;
  createdAt: string;
  messages: ConversationMessage[];
  signalCount?: number;
  /** Max negativity seen across this customer’s signals (peak). */
  peakScore?: number;
  /** Seconds from handoff opened to first agent reply (SLA). */
  firstResponseSeconds?: number;
}

export interface Product {
  id: string;
  name: string;
  category: string;
  tags?: string[];
  sizes?: string[];
  price?: string;
  link?: string;
  description?: string;
  features?: string[];
}

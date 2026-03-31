import type { Metadata } from 'next';
import Link from 'next/link';

export const metadata: Metadata = {
  title: 'FitLoop Concierge+ Dashboard',
  description: 'Lead pipeline, agent inbox, and analytics for FitLoop Concierge+',
};

const navLinks = [
  { href: '/', label: 'Overview' },
  { href: '/leads', label: 'Leads' },
  { href: '/handoffs', label: 'Handoffs' },
  { href: '/products', label: 'Products' },
  { href: '/analytics', label: 'Analytics' },
];

export default function DashboardLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="min-h-screen flex">
      <aside className="w-60 shrink-0 border-r border-white/10 bg-gray-950/55 backdrop-blur-md flex flex-col p-5 gap-1">
        <div className="mb-8 px-1 pt-1 pb-4 border-b border-white/10">
          <p className="text-lg font-semibold tracking-tight text-white">FitLoop</p>
          <p className="text-sm font-medium text-indigo-300/95 tracking-wide mt-0.5">Concierge+</p>
          <p className="text-[10px] text-gray-500 mt-2 leading-snug">Premium fitness &amp; lifestyle</p>
        </div>
        {navLinks.map(({ href, label }) => (
          <Link
            key={href}
            href={href}
            className="px-3 py-2.5 rounded-lg text-sm text-gray-200 hover:bg-white/10 hover:text-white transition-colors"
          >
            {label}
          </Link>
        ))}
      </aside>
      <main className="flex-1 overflow-auto p-6">{children}</main>
    </div>
  );
}

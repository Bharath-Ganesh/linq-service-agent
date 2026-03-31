import { notFound } from 'next/navigation';
import Link from 'next/link';
import { fetchProduct } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function ProductDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const p = await fetchProduct(id).catch(() => null);
  if (!p) notFound();
  const shareHref = `/products/${p.id}`;

  return (
    <div className="max-w-4xl mx-auto space-y-6">
      <div className="flex items-center gap-3">
        <Link href="/products" className="text-xs text-gray-500 hover:text-gray-300">
          ← Back to products
        </Link>
      </div>

      <div className="bg-gray-900 border border-gray-800 rounded-2xl p-5 space-y-4">
        <div className="flex items-start justify-between gap-4 flex-wrap">
          <div>
            <h1 className="text-xl font-bold text-white">{p.name}</h1>
            <p className="text-xs text-gray-500 mt-1">{p.category}</p>
          </div>
          {p.price && (
            <span className="text-xs px-3 py-1 bg-indigo-900/40 border border-indigo-800 text-indigo-200 rounded-full">
              {p.price}
            </span>
          )}
        </div>

        {p.description && <p className="text-sm text-gray-200">{p.description}</p>}

        {p.features?.length ? (
          <div className="space-y-2">
            <p className="text-xs font-semibold text-gray-400 uppercase tracking-widest">
              Key features
            </p>
            <ul className="list-disc list-inside text-sm text-gray-200">
              {p.features.slice(0, 6).map((f) => (
                <li key={f}>{f}</li>
              ))}
            </ul>
          </div>
        ) : null}

        {p.sizes?.length ? (
          <div className="space-y-2">
            <p className="text-xs font-semibold text-gray-400 uppercase tracking-widest">
              Sizes
            </p>
            <div className="flex flex-wrap gap-2">
              {p.sizes.slice(0, 12).map((s) => (
                <span
                  key={s}
                  className="text-xs px-3 py-1 rounded-full bg-gray-950/70 border border-gray-800 text-gray-200"
                >
                  {s}
                </span>
              ))}
            </div>
          </div>
        ) : null}

        {/* The link the agent provides might point to this page; show it plainly too. */}
        <div className="pt-2 border-t border-gray-800">
          <p className="text-xs font-semibold text-gray-400 uppercase tracking-widest mb-2">
            Shareable link
          </p>
          <p className="text-sm text-indigo-200">
            <Link href={shareHref} className="underline">
              {shareHref}
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}


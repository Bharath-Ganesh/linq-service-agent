import Link from 'next/link';
import { fetchProducts } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function ProductsPage() {
  const products = await fetchProducts().catch(() => []);

  return (
    <div className="max-w-4xl mx-auto space-y-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-white">Products</h1>
        <span className="text-sm text-gray-500">{products.length} items</span>
      </div>
      <p className="text-xs text-gray-500">
        Demo catalog powering the FitLoop chat. Click any item to see details (and a link you can share).
      </p>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
        {products.map((p) => (
          <Link
            key={p.id}
            href={`/products/${p.id}`}
            className="block bg-gray-900 border border-gray-800 rounded-2xl p-4 hover:border-indigo-700 hover:bg-gray-800 transition-all"
          >
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <p className="font-semibold text-sm text-gray-100 truncate">{p.name}</p>
                <p className="text-xs text-gray-500">{p.category}</p>
              </div>
              {p.price && (
                <span className="text-xs px-2 py-1 rounded-full bg-indigo-900/40 border border-indigo-800 text-indigo-200 shrink-0">
                  {p.price}
                </span>
              )}
            </div>

            {p.features?.[0] && (
              <p className="text-xs text-gray-400 mt-2">
                {p.features[0]}
              </p>
            )}
          </Link>
        ))}
      </div>
    </div>
  );
}


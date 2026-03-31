import { NextRequest, NextResponse } from 'next/server';

const upstream =
  process.env.API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_API_URL ?? 'http://localhost:8080';

export async function POST(_req: NextRequest, ctx: { params: Promise<{ id: string }> }) {
  const { id } = await ctx.params;
  const secret = process.env.API_SECRET ?? '';

  const res = await fetch(`${upstream}/api/handoffs/${encodeURIComponent(id)}/resolve`, {
    method: 'POST',
    headers: {
      Authorization: `Bearer ${secret}`,
    },
  });

  const text = await res.text();
  const ct = res.headers.get('Content-Type') ?? '';
  if (!ct.includes('application/json')) {
    return new NextResponse(text, { status: res.status });
  }
  try {
    return NextResponse.json(JSON.parse(text), { status: res.status });
  } catch {
    return new NextResponse(text, { status: res.status });
  }
}

import { NextRequest, NextResponse } from 'next/server';

const upstream =
  process.env.API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_API_URL ?? 'http://localhost:8080';

export async function GET() {
  const secret = process.env.API_SECRET ?? '';
  const res = await fetch(`${upstream}/api/agent/availability`, {
    headers: { Authorization: `Bearer ${secret}` },
    cache: 'no-store',
  });
  const text = await res.text();
  if (!res.ok) {
    return new NextResponse(text, { status: res.status });
  }
  try {
    return NextResponse.json(JSON.parse(text), { status: res.status });
  } catch {
    return new NextResponse(text, { status: res.status });
  }
}

export async function PUT(req: NextRequest) {
  const secret = process.env.API_SECRET ?? '';
  let body: unknown;
  try {
    body = await req.json();
  } catch {
    return NextResponse.json({ error: 'invalid json' }, { status: 400 });
  }
  const res = await fetch(`${upstream}/api/agent/availability`, {
    method: 'PUT',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${secret}`,
    },
    body: JSON.stringify(body),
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

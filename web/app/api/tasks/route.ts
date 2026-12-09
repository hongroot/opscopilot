import { NextRequest, NextResponse } from "next/server";

const apiBase = process.env.OPSCOPILOT_API_URL ?? "http://127.0.0.1:8080";

export async function GET(request: NextRequest) {
  try {
    const query = request.nextUrl.searchParams.toString();
    const upstream = await fetch(`${apiBase}/api/v1/tasks${query ? `?${query}` : ""}`, { cache: "no-store" });
    return new NextResponse(await upstream.text(), {
      status: upstream.status,
      headers: { "content-type": upstream.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return NextResponse.json({ error: "api_unavailable", message: "OPS AGENT API is unavailable" }, { status: 502 });
  }
}

export async function POST(request: NextRequest) {
  try {
    const body = await request.text();
    const upstream = await fetch(`${apiBase}/api/v1/tasks`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body,
      cache: "no-store",
    });
    return new NextResponse(await upstream.text(), {
      status: upstream.status,
      headers: { "content-type": upstream.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return NextResponse.json({ error: "api_unavailable", message: "OPS AGENT API is unavailable" }, { status: 502 });
  }
}

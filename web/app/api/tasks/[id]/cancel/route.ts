import { NextResponse } from "next/server";

const apiBase = process.env.OPSCOPILOT_API_URL ?? "http://127.0.0.1:8080";

export async function POST(_request: Request, context: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await context.params;
    const upstream = await fetch(`${apiBase}/api/v1/tasks/${encodeURIComponent(id)}/cancel`, {
      method: "POST",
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

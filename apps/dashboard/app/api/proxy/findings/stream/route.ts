import { NextResponse } from "next/server";

const API_BASE = process.env.API_URL || "http://localhost:8081";

export async function GET() {
  const upstream = `${API_BASE}/api/v1/findings/stream`;

  const res = await fetch(upstream, {
    headers: {
      Accept: "text/event-stream",
    },
  });

  if (!res.ok) {
    return NextResponse.json(
      { error: "upstream error", status: res.status },
      { status: res.status },
    );
  }

  // Stream the response through.
  const reader = res.body?.getReader();
  if (!reader) {
    return NextResponse.json(
      { error: "no body" },
      { status: 500 },
    );
  }

  const stream = new ReadableStream({
    async start(controller) {
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        controller.enqueue(value);
      }
      controller.close();
    },
  });

  return new Response(stream, {
    headers: {
      "Content-Type": "text/event-stream",
      "Cache-Control": "no-cache",
      Connection: "keep-alive",
    },
  });
}

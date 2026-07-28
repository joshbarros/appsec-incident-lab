import { NextResponse } from "next/server";

const API_BASE = process.env.API_URL || "http://localhost:8081";
const API_KEY = process.env.API_KEY || "dev-admin-key-change-me";

export async function GET(request: Request) {
  const { search } = new URL(request.url);
  const upstream = `${API_BASE}/api/v1/findings/aggregate${search}`;

  const res = await fetch(upstream, {
    headers: {
      "X-API-Key": API_KEY,
      "X-Tenant-Id": "acme-corp",
    },
  });

  if (!res.ok) {
    return NextResponse.json(
      { error: "upstream error", status: res.status },
      { status: res.status },
    );
  }

  const data = await res.json();
  return NextResponse.json(data);
}

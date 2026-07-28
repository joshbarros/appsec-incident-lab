"use client";

import { useEffect, useState } from "react";
import { Finding } from "@/lib/types";

interface SSEClientProps {
  onFinding: (finding: Finding) => void;
}

export function SSEClient({ onFinding }: SSEClientProps) {
  const [connected, setConnected] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const eventSource = new EventSource("/api/proxy/findings/stream");

    eventSource.addEventListener("connected", () => {
      setConnected(true);
      setError(null);
    });

    eventSource.addEventListener("finding", (event) => {
      try {
        const finding: Finding = JSON.parse(event.data);
        onFinding(finding);
      } catch (e) {
        console.error("Failed to parse SSE finding:", e);
      }
    });

    eventSource.addEventListener("error", () => {
      setConnected(false);
      setError("Connection lost — reconnecting...");
    });

    return () => {
      eventSource.close();
    };
  }, [onFinding]);

  return (
    <div className="flex items-center gap-2">
      <span
        className={`relative flex h-2.5 w-2.5 ${connected ? "" : "opacity-50"}`}
      >
        {connected && (
          <>
            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75"></span>
            <span className="relative inline-flex h-2.5 w-2.5 rounded-full bg-emerald-500"></span>
          </>
        )}
        {!connected && (
          <span className="relative inline-flex h-2.5 w-2.5 rounded-full bg-yellow-500"></span>
        )}
      </span>
      <span className="text-xs text-muted-foreground">
        {error || (connected ? "Live" : "Connecting...")}
      </span>
    </div>
  );
}

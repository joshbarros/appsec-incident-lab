"use client";

import { useEffect, useState } from "react";
import { StatCard } from "@/components/stat-card";
import { SeverityChart } from "@/components/severity-chart";
import { FindingsTable } from "@/components/findings-table";
import { Finding, DashboardStats } from "@/lib/types";
import {
  ShieldAlert,
  ShieldCheck,
  Activity,
  Layers,
  AlertTriangle,
  Clock,
  FileText,
  BarChart3,
} from "lucide-react";
import Link from "next/link";
import { SSEClient } from "@/components/sse-client";

const severityColors: Record<string, string> = {
  critical: "#f87171",
  high: "#fb923c",
  medium: "#facc15",
  low: "#60a5fa",
  informational: "#94a3b8",
};

export default function DashboardPage() {
  const [findings, setFindings] = useState<Finding[]>([]);
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    async function load() {
      try {
        const res = await fetch("/api/proxy/findings?limit=50");
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const data = await res.json();
        const items: Finding[] = data.items || [];
        setFindings(items);

        const computed: DashboardStats = {
          total: items.length,
          critical: items.filter((f) => f.severity === "critical").length,
          high: items.filter((f) => f.severity === "high").length,
          medium: items.filter((f) => f.severity === "medium").length,
          low: items.filter((f) => f.severity === "low").length,
          informational: items.filter((f) => f.severity === "informational")
            .length,
          processed: items.filter((f) => f.processing_status === "processed")
            .length,
          queued: items.filter((f) => f.processing_status === "queued").length,
          failed: items.filter((f) => f.processing_status === "failed").length,
        };
        setStats(computed);
      } catch (e) {
        setError(e instanceof Error ? e.message : "Unknown error");
      } finally {
        setLoading(false);
      }
    }
    load();
  }, []);

  const handleNewFinding = (finding: Finding) => {
    setFindings((prev) => [finding, ...prev]);
    setStats((prev) => {
      if (!prev) return prev;
      return {
        ...prev,
        total: prev.total + 1,
        [finding.severity]: (prev as any)[finding.severity] + 1,
        queued:
          finding.processing_status === "queued"
            ? prev.queued + 1
            : prev.queued,
      };
    });
  };

  const severityData = stats
    ? [
        {
          name: "Critical",
          value: stats.critical,
          color: severityColors.critical,
        },
        { name: "High", value: stats.high, color: severityColors.high },
        { name: "Medium", value: stats.medium, color: severityColors.medium },
        { name: "Low", value: stats.low, color: severityColors.low },
        {
          name: "Info",
          value: stats.informational,
          color: severityColors.informational,
        },
      ].filter((d) => d.value > 0)
    : [];

  return (
    <div className="min-h-screen bg-background">
      {/* Header */}
      <header className="border-b border-border bg-card/50 backdrop-blur">
        <div className="mx-auto flex max-w-7xl items-center justify-between px-6 py-4">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-primary text-primary-foreground">
              <ShieldAlert className="h-5 w-5" />
            </div>
            <div>
              <h1 className="text-lg font-bold tracking-tight text-foreground">
                AppSec Incident Lab
              </h1>
              <p className="text-xs text-muted-foreground">
                Real-time findings dashboard
              </p>
            </div>
          </div>
          <div className="flex items-center gap-4">
            <SSEClient onFinding={handleNewFinding} />
            <Link
              href="/analytics"
              className="flex items-center gap-2 rounded-lg border border-border px-3 py-2 text-sm font-medium text-foreground hover:bg-accent"
            >
              <BarChart3 className="h-4 w-4" />
              Analytics
            </Link>
            <Link
              href="/audit-logs"
              className="flex items-center gap-2 rounded-lg border border-border px-3 py-2 text-sm font-medium text-foreground hover:bg-accent"
            >
              <FileText className="h-4 w-4" />
              Audit Logs
            </Link>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-6 py-8">
        {loading && (
          <div className="flex items-center justify-center py-20">
            <div className="h-8 w-8 animate-spin rounded-full border-2 border-primary border-t-transparent"></div>
          </div>
        )}

        {error && (
          <div className="rounded-xl border border-destructive/20 bg-destructive/10 p-6 text-center">
            <AlertTriangle className="mx-auto h-8 w-8 text-destructive" />
            <p className="mt-3 text-sm font-medium text-destructive">
              Failed to load findings
            </p>
            <p className="mt-1 text-xs text-muted-foreground">{error}</p>
          </div>
        )}

        {!loading && !error && stats && (
          <>
            {/* Stats grid */}
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <StatCard
                title="Total Findings"
                value={stats.total}
                subtitle="Across all tenants"
                icon={<Layers className="h-5 w-5" />}
              />
              <StatCard
                title="Critical"
                value={stats.critical}
                subtitle="Immediate attention"
                icon={<ShieldAlert className="h-5 w-5" />}
                trend={{
                  value: stats.critical > 0 ? 100 : 0,
                  label: "of total",
                }}
              />
              <StatCard
                title="Processed"
                value={stats.processed}
                subtitle="Enrichment complete"
                icon={<ShieldCheck className="h-5 w-5" />}
              />
              <StatCard
                title="Queued"
                value={stats.queued}
                subtitle="Awaiting enrichment"
                icon={<Clock className="h-5 w-5" />}
              />
            </div>

            {/* Charts + Table */}
            <div className="mt-6 grid gap-6 lg:grid-cols-3">
              <div className="lg:col-span-1">
                <SeverityChart data={severityData} />
              </div>
              <div className="lg:col-span-2">
                <FindingsTable findings={findings} />
              </div>
            </div>

            {/* Processing status bar */}
            <div className="mt-6 rounded-xl border border-border bg-card p-5 shadow-sm">
              <h3 className="text-sm font-semibold text-foreground">
                Processing Pipeline
              </h3>
              <div className="mt-4 flex items-center gap-4">
                <div className="flex-1">
                  <div className="flex justify-between text-xs text-muted-foreground">
                    <span>Queued</span>
                    <span>{stats.queued}</span>
                  </div>
                  <div className="mt-1 h-2 overflow-hidden rounded-full bg-muted">
                    <div
                      className="h-full rounded-full bg-yellow-400"
                      style={{
                        width: `${stats.total > 0 ? (stats.queued / stats.total) * 100 : 0}%`,
                      }}
                    />
                  </div>
                </div>
                <div className="flex-1">
                  <div className="flex justify-between text-xs text-muted-foreground">
                    <span>Processed</span>
                    <span>{stats.processed}</span>
                  </div>
                  <div className="mt-1 h-2 overflow-hidden rounded-full bg-muted">
                    <div
                      className="h-full rounded-full bg-emerald-400"
                      style={{
                        width: `${stats.total > 0 ? (stats.processed / stats.total) * 100 : 0}%`,
                      }}
                    />
                  </div>
                </div>
                <div className="flex-1">
                  <div className="flex justify-between text-xs text-muted-foreground">
                    <span>Failed</span>
                    <span>{stats.failed}</span>
                  </div>
                  <div className="mt-1 h-2 overflow-hidden rounded-full bg-muted">
                    <div
                      className="h-full rounded-full bg-red-400"
                      style={{
                        width: `${stats.total > 0 ? (stats.failed / stats.total) * 100 : 0}%`,
                      }}
                    />
                  </div>
                </div>
              </div>
            </div>
          </>
        )}
      </main>
    </div>
  );
}

"use client";

import { Finding } from "@/lib/types";
import { cn } from "@/lib/utils";
import {
  Shield,
  AlertTriangle,
  AlertCircle,
  Info,
  CheckCircle2,
} from "lucide-react";

interface FindingsTableProps {
  findings: Finding[];
}

const severityConfig = {
  critical: { icon: Shield, color: "text-red-400", bg: "bg-red-400/10" },
  high: {
    icon: AlertTriangle,
    color: "text-orange-400",
    bg: "bg-orange-400/10",
  },
  medium: {
    icon: AlertCircle,
    color: "text-yellow-400",
    bg: "bg-yellow-400/10",
  },
  low: { icon: Info, color: "text-blue-400", bg: "bg-blue-400/10" },
  informational: {
    icon: CheckCircle2,
    color: "text-slate-400",
    bg: "bg-slate-400/10",
  },
};

const statusConfig = {
  open: "bg-emerald-500/10 text-emerald-400",
  acknowledged: "bg-blue-500/10 text-blue-400",
  in_progress: "bg-yellow-500/10 text-yellow-400",
  resolved: "bg-slate-500/10 text-slate-400",
  false_positive: "bg-purple-500/10 text-purple-400",
};

export function FindingsTable({ findings }: FindingsTableProps) {
  return (
    <div className="rounded-xl border border-border bg-card shadow-sm">
      <div className="border-b border-border px-5 py-4">
        <h3 className="text-sm font-semibold text-foreground">
          Recent Findings
        </h3>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="bg-muted/30 text-muted-foreground">
            <tr>
              <th className="px-5 py-3 font-medium">Severity</th>
              <th className="px-5 py-3 font-medium">Title</th>
              <th className="px-5 py-3 font-medium">Scanner</th>
              <th className="px-5 py-3 font-medium">Status</th>
              <th className="px-5 py-3 font-medium">Priority</th>
              <th className="px-5 py-3 font-medium">Created</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {findings.length === 0 && (
              <tr>
                <td
                  colSpan={6}
                  className="px-5 py-8 text-center text-muted-foreground"
                >
                  No findings yet. Run the smoke test or create one via the API.
                </td>
              </tr>
            )}
            {findings.map((f) => {
              const sev =
                severityConfig[f.severity] || severityConfig.informational;
              const Icon = sev.icon;
              return (
                <tr key={f.id} className="transition-colors hover:bg-muted/20">
                  <td className="px-5 py-3">
                    <div
                      className={cn(
                        "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium",
                        sev.bg,
                        sev.color,
                      )}
                    >
                      <Icon className="h-3.5 w-3.5" />
                      <span className="capitalize">{f.severity}</span>
                    </div>
                  </td>
                  <td
                    className="px-5 py-3 max-w-xs truncate text-foreground"
                    title={f.title}
                  >
                    {f.title}
                  </td>
                  <td className="px-5 py-3 text-muted-foreground">
                    {f.scanner}
                  </td>
                  <td className="px-5 py-3">
                    <span
                      className={cn(
                        "inline-flex rounded-full px-2.5 py-1 text-xs font-medium",
                        statusConfig[f.status],
                      )}
                    >
                      {f.status.replace("_", " ")}
                    </span>
                  </td>
                  <td className="px-5 py-3">
                    <div className="flex items-center gap-2">
                      <div className="h-1.5 w-16 overflow-hidden rounded-full bg-muted">
                        <div
                          className="h-full rounded-full bg-primary"
                          style={{
                            width: `${Math.min(f.priority_score, 100)}%`,
                          }}
                        />
                      </div>
                      <span className="text-xs text-muted-foreground">
                        {f.priority_score}
                      </span>
                    </div>
                  </td>
                  <td className="px-5 py-3 text-xs text-muted-foreground">
                    {new Date(f.created_at).toLocaleDateString()}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}

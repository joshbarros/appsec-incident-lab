export interface Finding {
  id: string;
  tenant_id: string;
  scanner: string;
  external_id: string;
  repository: string;
  application: string;
  environment: string;
  title: string;
  description: string;
  severity: "critical" | "high" | "medium" | "low" | "informational";
  cvss_score: number;
  cwe: string;
  file_path: string;
  line_number: number;
  status:
    | "open"
    | "acknowledged"
    | "in_progress"
    | "resolved"
    | "false_positive";
  priority_score: number;
  remediation_guidance: string;
  processing_status: string;
  retry_count: number;
  processing_version: number;
  internet_exposed: boolean;
  repository_critical: boolean;
  created_at: string;
  updated_at: string;
  processed_at: string | null;
  correlation_id: string;
  schema_version: number;
}

export interface DashboardStats {
  total: number;
  critical: number;
  high: number;
  medium: number;
  low: number;
  informational: number;
  processed: number;
  queued: number;
  failed: number;
}

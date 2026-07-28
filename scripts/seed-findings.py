#!/usr/bin/env python3
"""
seed-findings.py — Populate MongoDB with realistic AppSec findings.

Usage:
  python scripts/seed-findings.py          # seed 50 findings
  python scripts/seed-findings.py --count 200
  python scripts/seed-findings.py --clear  # drop collection first

Requires: motor (async MongoDB driver)
"""

import argparse
import asyncio
import random
import sys
from datetime import datetime, timezone
from uuid import uuid4

from motor.motor_asyncio import AsyncIOMotorClient


# ---------------------------------------------------------------------------
# Realistic finding templates
# ---------------------------------------------------------------------------

SAST_TEMPLATES = [
    {
        "title": "SQL Injection in user search endpoint",
        "description": "User input is concatenated directly into a SQL query in `UserRepository.search()`. An attacker can inject arbitrary SQL via the `q` parameter.",
        "severity": "critical",
        "cvss_score": 9.8,
        "cwe_id": "CWE-89",
        "category": "sast",
        "tool": "semgrep",
        "rule_id": "java.sql.injection",
        "file_path": "src/main/java/com/acme/repository/UserRepository.java",
        "line_number": 42,
        "code_snippet": "String sql = \"SELECT * FROM users WHERE name LIKE '%\" + q + \"%'\";",
        "remediation": "Use parameterized queries: `PreparedStatement stmt = conn.prepareStatement(\"SELECT * FROM users WHERE name LIKE ?\"); stmt.setString(1, \"%\" + q + \"%\");`",
    },
    {
        "title": "Cross-Site Scripting (XSS) in comment rendering",
        "description": "User comments are rendered without HTML escaping in `comment.html`. Allows stored XSS.",
        "severity": "high",
        "cvss_score": 7.1,
        "cwe_id": "CWE-79",
        "category": "sast",
        "tool": "semgrep",
        "rule_id": "html.unescaped-output",
        "file_path": "templates/comment.html",
        "line_number": 15,
        "code_snippet": "<div class=\"comment\">{{ comment.body | safe }}</div>",
        "remediation": "Remove `| safe` filter or use `{{ comment.body | e }}` to HTML-escape output.",
    },
    {
        "title": "Hardcoded AWS access key in configuration",
        "description": "AWS access key ID `AKIA...` found hardcoded in `config/production.yml`. This credential may grant access to production S3 buckets.",
        "severity": "critical",
        "cvss_score": 8.6,
        "cwe_id": "CWE-798",
        "category": "sast",
        "tool": "gitleaks",
        "rule_id": "aws-access-key",
        "file_path": "config/production.yml",
        "line_number": 7,
        "code_snippet": "aws_access_key_id: AKIAIOSFODNN7EXAMPLE",
        "remediation": "Rotate the exposed key immediately. Move secrets to AWS Secrets Manager or environment variables.",
    },
    {
        "title": "Insecure deserialization in session handler",
        "description": "`ObjectInputStream.readObject()` is called on untrusted data in `SessionManager.deserialize()`. Enables remote code execution.",
        "severity": "critical",
        "cvss_score": 10.0,
        "cwe_id": "CWE-502",
        "category": "sast",
        "tool": "semgrep",
        "rule_id": "java.insecure-deserialization",
        "file_path": "src/main/java/com/acme/session/SessionManager.java",
        "line_number": 88,
        "code_snippet": "Object obj = new ObjectInputStream(input).readObject();",
        "remediation": "Use JSON or protobuf for serialization. If Java serialization is required, implement a whitelist of allowed classes.",
    },
    {
        "title": "Missing CSRF token on state-changing endpoint",
        "description": "The `/api/transfer` endpoint accepts POST requests without validating a CSRF token. Allows cross-site request forgery.",
        "severity": "high",
        "cvss_score": 6.8,
        "cwe_id": "CWE-352",
        "category": "sast",
        "tool": "semgrep",
        "rule_id": "csrf.missing-token",
        "file_path": "src/main/java/com/acme/controller/TransferController.java",
        "line_number": 31,
        "code_snippet": "@PostMapping(\"/api/transfer\")\npublic ResponseEntity transfer(@RequestBody TransferRequest req) { ... }",
        "remediation": "Add `@RequireCsrfToken` annotation or validate `X-CSRF-Token` header against the session.",
    },
    {
        "title": "Weak password hashing (MD5)",
        "description": "Passwords are hashed with MD5 in `AuthService.hashPassword()`. MD5 is cryptographically broken and allows fast brute-force attacks.",
        "severity": "high",
        "cvss_score": 7.5,
        "cwe_id": "CWE-916",
        "category": "sast",
        "tool": "semgrep",
        "rule_id": "crypto.weak-hash",
        "file_path": "src/main/java/com/acme/service/AuthService.java",
        "line_number": 55,
        "code_snippet": "return DigestUtils.md5Hex(password);",
        "remediation": "Use bcrypt, scrypt, or Argon2id. Example: `BCrypt.hashpw(password, BCrypt.gensalt(12))`.",
    },
    {
        "title": "Path traversal in file download endpoint",
        "description": "The `filename` parameter is not sanitized before being passed to `FileInputStream` in `DocumentController.download()`.",
        "severity": "high",
        "cvss_score": 7.5,
        "cwe_id": "CWE-22",
        "category": "sast",
        "tool": "semgrep",
        "rule_id": "path-traversal.unsanitized",
        "file_path": "src/main/java/com/acme/controller/DocumentController.java",
        "line_number": 72,
        "code_snippet": "File file = new File(\"uploads/\" + filename);",
        "remediation": "Validate filename against a whitelist or use `Path.normalize()` and check the resolved path is within `uploads/`.",
    },
    {
        "title": "Insecure CORS configuration",
        "description": "`Access-Control-Allow-Origin: *` is set on all API responses, allowing any domain to make authenticated requests.",
        "severity": "medium",
        "cvss_score": 5.3,
        "cwe_id": "CWE-942",
        "category": "sast",
        "tool": "semgrep",
        "rule_id": "cors.wildcard-origin",
        "file_path": "src/main/java/com/acme/config/SecurityConfig.java",
        "line_number": 28,
        "code_snippet": "response.setHeader(\"Access-Control-Allow-Origin\", \"*\");",
        "remediation": "Restrict to known origins: `response.setHeader(\"Access-Control-Allow-Origin\", \"https://app.acme.com\");`",
    },
]

DAST_TEMPLATES = [
    {
        "title": "Open SSH port (22) exposed to internet",
        "description": "Port 22/TCP is open on the public IP. Brute-force SSH attacks are possible.",
        "severity": "high",
        "cvss_score": 7.0,
        "cwe_id": "CWE-284",
        "category": "dast",
        "tool": "nmap",
        "rule_id": "open-port-ssh",
        "file_path": "n/a",
        "line_number": 0,
        "code_snippet": "22/tcp open ssh",
        "remediation": "Restrict SSH to a bastion host or VPN. Disable password auth, use key-based auth only.",
    },
    {
        "title": "Missing Content-Security-Policy header",
        "description": "The application does not set a Content-Security-Policy header, increasing the impact of XSS vulnerabilities.",
        "severity": "medium",
        "cvss_score": 5.0,
        "cwe_id": "CWE-693",
        "category": "dast",
        "tool": "zap",
        "rule_id": "csp.missing",
        "file_path": "n/a",
        "line_number": 0,
        "code_snippet": "Content-Security-Policy: [missing]",
        "remediation": "Add `Content-Security-Policy: default-src 'self'; script-src 'self';` to all responses.",
    },
    {
        "title": "TLS 1.0 and 1.1 enabled",
        "description": "The server accepts TLS 1.0 and 1.1 connections, which are vulnerable to POODLE and BEAST attacks.",
        "severity": "high",
        "cvss_score": 6.5,
        "cwe_id": "CWE-326",
        "category": "dast",
        "tool": "testssl",
        "rule_id": "tls.old-version",
        "file_path": "n/a",
        "line_number": 0,
        "code_snippet": "TLS 1.0: yes\nTLS 1.1: yes",
        "remediation": "Disable TLS 1.0/1.1. Enable TLS 1.2+ only with strong cipher suites.",
    },
    {
        "title": "Missing Strict-Transport-Security header",
        "description": "No HSTS header is set. Users may be downgraded to HTTP by MITM attackers.",
        "severity": "medium",
        "cvss_score": 5.0,
        "cwe_id": "CWE-319",
        "category": "dast",
        "tool": "zap",
        "rule_id": "hsts.missing",
        "file_path": "n/a",
        "line_number": 0,
        "code_snippet": "Strict-Transport-Security: [missing]",
        "remediation": "Add `Strict-Transport-Security: max-age=31536000; includeSubDomains; preload`.",
    },
    {
        "title": "Exposed .git directory",
        "description": "The `.git` directory is accessible via HTTP, allowing source code extraction.",
        "severity": "high",
        "cvss_score": 7.5,
        "cwe_id": "CWE-548",
        "category": "dast",
        "tool": "zap",
        "rule_id": "info-disclosure.git",
        "file_path": "n/a",
        "line_number": 0,
        "code_snippet": "GET /.git/config → 200 OK",
        "remediation": "Block access to `.git`, `.env`, and other sensitive paths in nginx or WAF rules.",
    },
]

SCA_TEMPLATES = [
    {
        "title": "Log4Shell (CVE-2021-44228) in log4j-core 2.14.1",
        "description": "log4j-core 2.14.1 is vulnerable to remote code execution via JNDI lookup. CVSS 10.0.",
        "severity": "critical",
        "cvss_score": 10.0,
        "cwe_id": "CWE-502",
        "category": "sca",
        "tool": "snyk",
        "rule_id": "SNYK-JAVA-ORGAPACHELOGGINGLOG4J-2314720",
        "file_path": "pom.xml",
        "line_number": 45,
        "code_snippet": "<dependency>\n  <groupId>org.apache.logging.log4j</groupId>\n  <artifactId>log4j-core</artifactId>\n  <version>2.14.1</version>\n</dependency>",
        "remediation": "Upgrade to log4j-core 2.17.1+ or 2.12.4+ (Java 7).",
    },
    {
        "title": "Spring4Shell (CVE-2022-22965) in spring-beans 5.3.17",
        "description": "spring-beans 5.3.17 allows remote code execution via data binding. CVSS 9.8.",
        "severity": "critical",
        "cvss_score": 9.8,
        "cwe_id": "CWE-94",
        "category": "sca",
        "tool": "snyk",
        "rule_id": "SNYK-JAVA-ORGSPRINGFRAMEWORK-2436751",
        "file_path": "pom.xml",
        "line_number": 38,
        "code_snippet": "<dependency>\n  <groupId>org.springframework</groupId>\n  <artifactId>spring-beans</artifactId>\n  <version>5.3.17</version>\n</dependency>",
        "remediation": "Upgrade to Spring Framework 5.3.18+ or 5.2.20+.",
    },
    {
        "title": "jackson-databind RCE (CVE-2020-8840)",
        "description": "jackson-databind 2.9.10.2 is vulnerable to remote code execution via polymorphic deserialization.",
        "severity": "critical",
        "cvss_score": 9.8,
        "cwe_id": "CWE-502",
        "category": "sca",
        "tool": "snyk",
        "rule_id": "SNYK-JAVA-COMFASTERXMLJACKSONCORE-559094",
        "file_path": "pom.xml",
        "line_number": 52,
        "code_snippet": "<dependency>\n  <groupId>com.fasterxml.jackson.core</groupId>\n  <artifactId>jackson-databind</artifactId>\n  <version>2.9.10.2</version>\n</dependency>",
        "remediation": "Upgrade to jackson-databind 2.9.10.4+ or 2.10.3+.",
    },
    {
        "title": "lodash prototype pollution (CVE-2019-10744)",
        "description": "lodash < 4.17.12 is vulnerable to prototype pollution via `merge`, `mergeWith`, and `defaultsDeep`.",
        "severity": "high",
        "cvss_score": 7.4,
        "cwe_id": "CWE-1321",
        "category": "sca",
        "tool": "npm audit",
        "rule_id": "GHSA-jf85-cpcp-j695",
        "file_path": "package.json",
        "line_number": 18,
        "code_snippet": "\"lodash\": \"^4.17.11\"",
        "remediation": "Upgrade to lodash 4.17.12+ or migrate to native ES methods.",
    },
    {
        "title": "axios SSRF vulnerability (CVE-2021-3749)",
        "description": "axios < 0.21.1 allows Server-Side Request Forgery via absolute URLs in `baseURL`.",
        "severity": "medium",
        "cvss_score": 5.9,
        "cwe_id": "CWE-918",
        "category": "sca",
        "tool": "npm audit",
        "rule_id": "GHSA-cph5-m8f7-6c5x",
        "file_path": "package.json",
        "line_number": 22,
        "code_snippet": "\"axios\": \"^0.21.0\"",
        "remediation": "Upgrade to axios 0.21.1+ or 0.24.0+.",
    },
]

SECRETS_TEMPLATES = [
    {
        "title": "GitHub personal access token in source code",
        "description": "A GitHub personal access token (`ghp_...`) was found in `scripts/deploy.sh`.",
        "severity": "critical",
        "cvss_score": 8.0,
        "cwe_id": "CWE-798",
        "category": "secrets",
        "tool": "gitleaks",
        "rule_id": "github-pat",
        "file_path": "scripts/deploy.sh",
        "line_number": 4,
        "code_snippet": "GITHUB_TOKEN=ghp_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
        "remediation": "Revoke the token in GitHub Settings → Developer settings → Personal access tokens. Use environment variables.",
    },
    {
        "title": "Private RSA key committed to repository",
        "description": "An unencrypted RSA private key was found in `config/id_rsa`. This key may grant SSH access to production servers.",
        "severity": "critical",
        "cvss_score": 9.1,
        "cwe_id": "CWE-798",
        "category": "secrets",
        "tool": "gitleaks",
        "rule_id": "private-key",
        "file_path": "config/id_rsa",
        "line_number": 1,
        "code_snippet": "-----BEGIN RSA PRIVATE KEY-----\nMIIEpAIBAAKCAQEA...",
        "remediation": "Remove the key from git history (BFG Repo-Cleaner). Rotate all keys. Use SSH agent forwarding.",
    },
    {
        "title": "Database connection string with password in config",
        "description": "A PostgreSQL connection string containing a plaintext password was found in `config/database.yml`.",
        "severity": "high",
        "cvss_score": 7.5,
        "cwe_id": "CWE-798",
        "category": "secrets",
        "tool": "gitleaks",
        "rule_id": "database-url",
        "file_path": "config/database.yml",
        "line_number": 3,
        "code_snippet": "DATABASE_URL=postgresql://admin:SuperSecret123@db.acme.com:5432/production",
        "remediation": "Move to environment variables or a secrets manager. Rotate the database password.",
    },
    {
        "title": "Slack webhook URL in frontend code",
        "description": "A Slack incoming webhook URL was found in `src/components/FeedbackForm.tsx`. Could be used to post spam messages.",
        "severity": "medium",
        "cvss_score": 5.3,
        "cwe_id": "CWE-798",
        "category": "secrets",
        "tool": "gitleaks",
        "rule_id": "slack-webhook",
        "file_path": "src/components/FeedbackForm.tsx",
        "line_number": 12,
        "code_snippet": "const SLACK_WEBHOOK = 'https://hooks.slack.example/services/TEXAMPLE/BEXAMPLE/EXAMPLEEXAMPLEEXAMPLE';",
        "remediation": "Move webhook URL to backend environment. Rotate the webhook in Slack admin panel.",
    },
]

IAC_TEMPLATES = [
    {
        "title": "S3 bucket with public read access",
        "description": "The `app-assets` S3 bucket has `acl = public-read`, exposing all objects to the internet.",
        "severity": "high",
        "cvss_score": 7.5,
        "cwe_id": "CWE-284",
        "category": "iac",
        "tool": "checkov",
        "rule_id": "CKV_AWS_20",
        "file_path": "terraform/s3.tf",
        "line_number": 8,
        "code_snippet": "resource \"aws_s3_bucket\" \"assets\" {\n  bucket = \"app-assets\"\n  acl    = \"public-read\"\n}",
        "remediation": "Set `acl = private` and use CloudFront OAI or signed URLs for access control.",
    },
    {
        "title": "Security group allows 0.0.0.0/0 on port 3389 (RDP)",
        "description": "The `app-sg` security group allows inbound RDP from any IP address.",
        "severity": "critical",
        "cvss_score": 9.0,
        "cwe_id": "CWE-284",
        "category": "iac",
        "tool": "checkov",
        "rule_id": "CKV_AWS_24",
        "file_path": "terraform/security_groups.tf",
        "line_number": 15,
        "code_snippet": "ingress {\n  from_port   = 3389\n  to_port     = 3389\n  protocol    = \"tcp\"\n  cidr_blocks = [\"0.0.0.0/0\"]\n}",
        "remediation": "Restrict to bastion host CIDR or VPN range. Disable RDP if not needed.",
    },
    {
        "title": "IAM policy with wildcard permissions",
        "description": "The `app-role` IAM policy grants `*:*` on `*`, violating least privilege.",
        "severity": "high",
        "cvss_score": 7.0,
        "cwe_id": "CWE-250",
        "category": "iac",
        "tool": "checkov",
        "rule_id": "CKV_AWS_40",
        "file_path": "terraform/iam.tf",
        "line_number": 22,
        "code_snippet": "policy = jsonencode({\n  Statement = [{\n    Effect   = \"Allow\"\n    Action   = \"*\"\n    Resource = \"*\"\n  }]\n})",
        "remediation": "Scope actions to required services (e.g., `s3:GetObject`, `s3:PutObject`) and resources to specific ARNs.",
    },
    {
        "title": "EKS cluster with public endpoint enabled",
        "description": "The EKS cluster has `endpoint_public_access = true` without restricted CIDRs.",
        "severity": "medium",
        "cvss_score": 5.8,
        "cwe_id": "CWE-284",
        "category": "iac",
        "tool": "checkov",
        "rule_id": "CKV_AWS_37",
        "file_path": "terraform/eks.tf",
        "line_number": 10,
        "code_snippet": "endpoint_public_access  = true\npublic_access_cidrs     = [\"0.0.0.0/0\"]",
        "remediation": "Set `endpoint_public_access = false` or restrict `public_access_cidrs` to office/VPN IPs.",
    },
]

ALL_TEMPLATES = SAST_TEMPLATES + DAST_TEMPLATES + SCA_TEMPLATES + SECRETS_TEMPLATES + IAC_TEMPLATES

# ---------------------------------------------------------------------------
# Seeding logic
# ---------------------------------------------------------------------------

STATUS_CYCLE = ["queued", "processing", "completed", "failed"]


def make_finding(template: dict, idx: int) -> dict:
    now = datetime.now(timezone.utc)
    status = random.choice(STATUS_CYCLE)
    return {
        "_id": str(uuid4()),
        "schema_version": 1,
        "title": template["title"],
        "description": template["description"],
        "severity": template["severity"],
        "cvss_score": template["cvss_score"],
        "cwe_id": template["cwe_id"],
        "category": template["category"],
        "tool": template["tool"],
        "rule_id": template["rule_id"],
        "file_path": template["file_path"],
        "line_number": template["line_number"],
        "code_snippet": template["code_snippet"],
        "remediation": template["remediation"],
        "status": status,
        "processing_status": status,
        "processing_version": 1 if status != "queued" else 0,
        "created_at": now,
        "updated_at": now,
        "enriched_at": now if status in ("completed", "failed") else None,
        "enrichment": {
            "priority_score": round(random.uniform(0.0, 100.0), 2),
            "risk_level": random.choice(["low", "medium", "high", "critical"]),
            "exploitability": random.choice(["none", "low", "medium", "high"]),
            "business_impact": random.choice(["low", "medium", "high", "critical"]),
            "affected_services": random.sample(
                ["api-gateway", "auth-service", "payment-service", "user-service", "notification-service"],
                k=random.randint(1, 3),
            ),
            "recommended_action": random.choice([
                "Patch immediately",
                "Review in next sprint",
                "Add to security backlog",
                "Schedule penetration test",
                "Update WAF rules",
            ]),
        } if status in ("completed", "failed") else None,
        "retry_count": random.randint(0, 3) if status == "failed" else 0,
        "last_error": random.choice([
            "enrichment timeout after 30s",
            "schema validation failed: missing required field 'cwe_id'",
            "downstream service unavailable: scoring-engine:8080",
            "MongoDB write conflict: duplicate key",
        ]) if status == "failed" else None,
    }


async def seed(mongo_uri: str, database: str, count: int, clear: bool) -> None:
    client = AsyncIOMotorClient(mongo_uri)
    db = client[database]
    collection = db["findings"]

    if clear:
        result = await collection.delete_many({})
        print(f"Cleared {result.deleted_count} existing findings.")

    # Ensure indexes exist (same as API bootstrap)
    await collection.create_index("status")
    await collection.create_index("severity")
    await collection.create_index("category")
    await collection.create_index("created_at")
    await collection.create_index("processing_status")
    await collection.create_index("enrichment.priority_score")
    await collection.create_index("_id", unique=True)

    findings = []
    for i in range(count):
        template = ALL_TEMPLATES[i % len(ALL_TEMPLATES)]
        findings.append(make_finding(template, i))

    if findings:
        await collection.insert_many(findings)
        print(f"Inserted {len(findings)} findings into {database}.findings")

    # Summary
    total = await collection.count_documents({})
    by_status = {}
    for s in STATUS_CYCLE:
        by_status[s] = await collection.count_documents({"status": s})
    by_severity = {}
    for sev in ["critical", "high", "medium", "low"]:
        by_severity[sev] = await collection.count_documents({"severity": sev})

    print(f"\nDatabase summary:")
    print(f"  Total findings: {total}")
    print(f"  By status:      {by_status}")
    print(f"  By severity:    {by_severity}")

    client.close()


def main() -> int:
    parser = argparse.ArgumentParser(description="Seed MongoDB with realistic AppSec findings")
    parser.add_argument("--count", type=int, default=50, help="Number of findings to insert")
    parser.add_argument("--clear", action="store_true", help="Drop existing findings first")
    parser.add_argument("--mongo-uri", default="mongodb://appsec:appsec_dev_only@localhost:27018/appsec?authSource=admin", help="MongoDB URI")
    parser.add_argument("--database", default="appsec", help="Database name")
    args = parser.parse_args()

    asyncio.run(seed(args.mongo_uri, args.database, args.count, args.clear))
    return 0


if __name__ == "__main__":
    sys.exit(main())

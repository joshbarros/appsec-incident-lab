"""Remediation guidance generator."""

from __future__ import annotations

from app.domain import Severity, generate_remediation_guidance


def test_remediation_cwe89_critical_has_sql_steps():
    g = generate_remediation_guidance("CWE-89", Severity.CRITICAL)
    assert "SQL injection" in g.summary
    assert any("parameterised" in s.lower() for s in g.steps)


def test_remediation_cwe79_high_has_xss_steps():
    g = generate_remediation_guidance("CWE-79", Severity.HIGH)
    assert any("xss" in s.lower() or "cross-site" in s.lower() for s in [g.summary])


def test_remediation_unknown_cwe_falls_back_to_severity():
    g = generate_remediation_guidance("CWE-99999", Severity.MEDIUM)
    assert g.summary  # not empty
    assert g.steps  # has steps


def test_remediation_always_returns_a_reference():
    g = generate_remediation_guidance("CWE-89", Severity.CRITICAL)
    assert g.references and "https://" in g.references[0]

# Alertmanager Webhook Receiver
# A minimal Flask app that receives Alertmanager webhooks and logs them.
# This makes the alerting stack demonstrable in the local lab.

from flask import Flask, request, jsonify
import logging
import sys

app = Flask(__name__)

# Configure logging to stdout so Docker captures it
logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s | %(levelname)s | %(message)s",
    stream=sys.stdout,
)
logger = logging.getLogger("alertmanager-webhook")


@app.route("/health", methods=["GET"])
def health():
    return jsonify({"status": "ok"}), 200


@app.route("/alerts", methods=["POST"])
def receive_alerts():
    data = request.get_json(force=True, silent=True) or {}
    alerts = data.get("alerts", [])
    for alert in alerts:
        status = alert.get("status", "unknown")
        labels = alert.get("labels", {})
        annotations = alert.get("annotations", {})
        logger.info(
            "ALERT received: status=%s alertname=%s severity=%s service=%s summary=%s",
            status,
            labels.get("alertname", "n/a"),
            labels.get("severity", "n/a"),
            labels.get("service", "n/a"),
            annotations.get("summary", "n/a"),
        )
    return jsonify({"received": len(alerts)}), 200


@app.route("/alerts/critical", methods=["POST"])
def receive_critical():
    data = request.get_json(force=True, silent=True) or {}
    alerts = data.get("alerts", [])
    for alert in alerts:
        labels = alert.get("labels", {})
        annotations = alert.get("annotations", {})
        logger.warning(
            "CRITICAL ALERT: alertname=%s service=%s summary=%s",
            labels.get("alertname", "n/a"),
            labels.get("service", "n/a"),
            annotations.get("summary", "n/a"),
        )
    return jsonify({"received": len(alerts)}), 200


@app.route("/alerts/warning", methods=["POST"])
def receive_warning():
    data = request.get_json(force=True, silent=True) or {}
    alerts = data.get("alerts", [])
    for alert in alerts:
        labels = alert.get("labels", {})
        annotations = alert.get("annotations", {})
        logger.info(
            "WARNING ALERT: alertname=%s service=%s summary=%s",
            labels.get("alertname", "n/a"),
            labels.get("service", "n/a"),
            annotations.get("summary", "n/a"),
        )
    return jsonify({"received": len(alerts)}), 200


@app.route("/alerts/appsec", methods=["POST"])
def receive_appsec():
    data = request.get_json(force=True, silent=True) or {}
    alerts = data.get("alerts", [])
    for alert in alerts:
        labels = alert.get("labels", {})
        annotations = alert.get("annotations", {})
        logger.info(
            "APPSEC ALERT: alertname=%s severity=%s service=%s summary=%s",
            labels.get("alertname", "n/a"),
            labels.get("severity", "n/a"),
            labels.get("service", "n/a"),
            annotations.get("summary", "n/a"),
        )
    return jsonify({"received": len(alerts)}), 200


if __name__ == "__main__":
    app.run(host="0.0.0.0", port=5001)

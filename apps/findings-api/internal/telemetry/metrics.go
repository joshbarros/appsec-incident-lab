package telemetry

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics groups all Prometheus instruments for the findings-api.
type Metrics struct {
	HTTPRequestsTotal   *prometheus.CounterVec
	HTTPRequestDuration *prometheus.HistogramVec
	HTTPInFlight        prometheus.Gauge
	FindingsCreated     *prometheus.CounterVec
	FindingsDuplicate   *prometheus.CounterVec
	RabbitmqPublish     *prometheus.CounterVec
	RabbitmqPubFailures *prometheus.CounterVec
	DependencyHealth    *prometheus.GaugeVec
	ReadinessFailures   prometheus.Counter
}

// NewMetrics registers instruments on the default Prometheus registry.
func NewMetrics(service string) *Metrics {
	return &Metrics{
		HTTPRequestsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Count of HTTP requests handled.",
		}, []string{"method", "endpoint", "status"}),
		HTTPRequestDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request latency in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "endpoint", "status"}),
		HTTPInFlight: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "http_requests_in_flight",
			Help: "Number of HTTP requests currently being processed.",
		}),
		FindingsCreated: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "findings_created_total",
			Help: "Count of findings successfully persisted.",
		}, []string{"severity", "scanner"}),
		FindingsDuplicate: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "findings_duplicate_total",
			Help: "Count of idempotency-key or unique-index duplicates.",
		}, []string{"reason"}),
		RabbitmqPublish: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "rabbitmq_publish_total",
			Help: "Count of outbox messages successfully published.",
		}, []string{"routing_key"}),
		RabbitmqPubFailures: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "rabbitmq_publish_failures_total",
			Help: "Count of outbox publish failures (will be retried).",
		}, []string{"routing_key"}),
		DependencyHealth: promauto.NewGaugeVec(prometheus.GaugeOpts{
			Name: "dependency_health",
			Help: "1 if the dependency is reachable, 0 otherwise (1m scrape).",
		}, []string{"dependency"}),
		ReadinessFailures: promauto.NewCounter(prometheus.CounterOpts{
			Name: "readiness_failures_total",
			Help: "Number of times /health/ready returned a non-200.",
		}),
	}
}

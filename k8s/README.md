# Kubernetes Deployment Guide

## Prerequisites

- Kubernetes cluster (local: minikube, kind, k3s; cloud: EKS, GKE, AKS)
- kubectl configured
- Ingress controller (nginx-ingress recommended)

## Quick Start

```bash
# 1. Create namespace and secrets
kubectl apply -f k8s/00-namespace.yml
kubectl apply -f k8s/01-config.yml

# 2. Update secrets (NEVER commit real values)
kubectl patch secret appsec-secrets -n appsec-incident-lab \
  --type='json' -p='[{"op": "replace", "path": "/data/MONGO_URI", "value":"'$(echo -n "mongodb://appsec:REAL_PASSWORD@mongodb:27017/appsec?authSource=admin" | base64)'"}]'

# 3. Deploy infrastructure
kubectl apply -f k8s/10-mongodb.yml
kubectl apply -f k8s/11-redis.yml
kubectl apply -f k8s/12-rabbitmq.yml

# 4. Deploy observability
kubectl apply -f k8s/30-observability.yml

# 5. Build and load images (for local clusters)
eval $(minikube docker-env)
docker compose build

# 6. Deploy applications
kubectl apply -f k8s/20-findings-api.yml
kubectl apply -f k8s/21-enrichment-worker.yml
kubectl apply -f k8s/22-dashboard.yml

# 7. Verify
kubectl get pods -n appsec-incident-lab
kubectl logs -n appsec-incident-lab -l app=findings-api
kubectl logs -n appsec-incident-lab -l app=enrichment-worker
```

## Architecture Notes

- **MongoDB**: StatefulSet with PVC for data persistence
- **Redis**: Deployment with emptyDir (ephemeral; use PVC for persistence)
- **RabbitMQ**: StatefulSet with PVC; management UI on port 15672
- **Findings API**: 2 replicas, RollingUpdate with zero-downtime
- **Worker**: 2 replicas, each with independent prefetch
- **Dashboard**: 2 replicas, server-side proxy to API
- **OTel Collector**: Single replica; traces → Tempo, metrics → Prometheus

## Production Hardening

- Use **external-secrets** or Vault for secret management
- Add **NetworkPolicies** to restrict pod-to-pod traffic
- Enable **PodDisruptionBudgets** for critical services
- Use **HorizontalPodAutoscaler** based on CPU/memory/custom metrics
- Add **cert-manager** for TLS on Ingress
- Replace emptyDir Redis with **Redis Cluster** or managed service
- Use **MongoDB ReplicaSet** for HA
- Add **RabbitMQ Quorum Queues** for HA

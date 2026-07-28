# AWS Deployment Guide

## Prerequisites

- AWS CLI configured with appropriate credentials
- Terraform >= 1.5.0 installed
- Docker images built and pushed to ECR

## Quick Start

```bash
cd terraform/aws

# 1. Initialize Terraform
terraform init

# 2. Plan
terraform plan -var="environment=staging"

# 3. Apply
terraform apply -var="environment=staging"

# 4. Get ALB DNS name
terraform output alb_dns_name
```

## Architecture

```
┌─────────────┐
│   Route 53  │ (optional)
└──────┬──────┘
       │
┌──────▼──────┐
│     ALB     │ ← Security Group (80/443)
└──────┬──────┘
       │
   ┌───┴───┐
   │       │
┌──▼──┐ ┌─▼───┐
│ API │ │Dash │ ← ECS Fargate (private subnets)
└──┬──┘ └─────┘
   │
┌──▼────────────────────────┐
│  ECS Cluster              │
│  - findings-api (2 tasks) │
│  - worker (2 tasks)       │
│  - dashboard (2 tasks)    │
└───────────────────────────┘
       │
   ┌───┴───┐
   │       │
┌──▼──┐ ┌─▼────┐ ┌──────┐
│Mongo│ │Redis │ │Rabbit│ ← Managed services (not in this module)
└─────┘ └──────┘ └──────┘
```

## Managed Services (not in Terraform — add separately)

| Service | AWS Equivalent | Notes |
|---------|---------------|-------|
| MongoDB | DocumentDB or MongoDB Atlas | Use TLS, auth, backup |
| Redis | ElastiCache Redis | Enable encryption, auth |
| RabbitMQ | Amazon MQ or Amazon MSK | Or self-managed on EC2 |
| Prometheus/Grafana | Amazon Managed Grafana + AMP | Or self-managed |

## Security

- ECS tasks run in **private subnets** (no public IP)
- ALB in **public subnets** with security group
- Secrets stored in **AWS Secrets Manager**
- ECR images scanned on push
- CloudWatch Logs with 7-day retention

## Cost Optimization

- Use **FARGATE_SPOT** for non-critical workloads
- Enable **Container Insights** for monitoring
- Set ECR lifecycle policies
- Use **Application Auto Scaling** for ECS services

## Outputs

```bash
terraform output
# alb_dns_name = "appsec-lab-staging-123456789.us-east-1.elb.amazonaws.com"
# ecr_repository_urls = { ... }
```

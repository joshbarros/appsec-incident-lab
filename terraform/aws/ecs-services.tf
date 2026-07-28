# ECS Task Definitions and Services

# CloudWatch Log Group
resource "aws_cloudwatch_log_group" "appsec" {
  name              = "/ecs/appsec-lab-${var.environment}"
  retention_in_days = 7
}

# IAM Role for ECS Task Execution
resource "aws_iam_role" "ecs_task_execution" {
  name = "appsec-lab-ecs-task-execution-${var.environment}"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Action = "sts:AssumeRole"
      Effect = "Allow"
      Principal = {
        Service = "ecs-tasks.amazonaws.com"
      }
    }]
  })
}

resource "aws_iam_role_policy_attachment" "ecs_task_execution" {
  role       = aws_iam_role.ecs_task_execution.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

# Secrets Manager for app secrets
resource "aws_secretsmanager_secret" "appsec" {
  name                    = "appsec-lab/${var.environment}/app"
  description             = "AppSec Incident Lab application secrets"
  recovery_window_in_days = 7
}

# Task Definition: Findings API
resource "aws_ecs_task_definition" "findings_api" {
  family                   = "appsec-lab-findings-api-${var.environment}"
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = aws_iam_role.ecs_task_execution.arn

  container_definitions = jsonencode([{
    name      = "findings-api"
    image     = "${aws_ecr_repository.findings_api.repository_url}:latest"
    essential = true
    portMappings = [{
      containerPort = 8080
      protocol      = "tcp"
    }]
    environment = [
      { name = "APP_ENV", value = var.environment },
      { name = "APP_SERVICE_NAME", value = "findings-api" },
      { name = "LOG_LEVEL", value = "info" },
      { name = "HTTP_ADDR", value = ":8080" },
      { name = "MONGO_DATABASE", value = "appsec" },
      { name = "RMQ_EXCHANGE", value = "appsec.findings" },
      { name = "RMQ_ROUTING_CREATED", value = "finding.created.v1" },
      { name = "JWT_ISSUER", value = "appsec-incident-lab" },
      { name = "JWT_AUDIENCE", value = "findings-api" },
      { name = "IDEMPOTENCY_TTL", value = "24h" },
      { name = "OUTBOX_POLL_EVERY", value = "1s" },
      { name = "OUTBOX_BATCH_SIZE", value = "50" },
    ]
    secrets = [
      { name = "MONGO_URI", valueFrom = "${aws_secretsmanager_secret.appsec.arn}:mongo_uri::" },
      { name = "REDIS_ADDR", valueFrom = "${aws_secretsmanager_secret.appsec.arn}:redis_addr::" },
      { name = "REDIS_PASSWORD", valueFrom = "${aws_secretsmanager_secret.appsec.arn}:redis_password::" },
      { name = "RABBIT_URI", valueFrom = "${aws_secretsmanager_secret.appsec.arn}:rabbit_uri::" },
      { name = "API_KEY", valueFrom = "${aws_secretsmanager_secret.appsec.arn}:api_key::" },
      { name = "JWT_SECRET", valueFrom = "${aws_secretsmanager_secret.appsec.arn}:jwt_secret::" },
      { name = "OTEL_EXPORTER_OTLP_ENDPOINT", valueFrom = "${aws_secretsmanager_secret.appsec.arn}:otlp_endpoint::" },
    ]
    logConfiguration = {
      logDriver = "awslogs"
      options = {
        awslogs-group         = aws_cloudwatch_log_group.appsec.name
        awslogs-region        = var.aws_region
        awslogs-stream-prefix = "findings-api"
      }
    }
    healthCheck = {
      command     = ["CMD-SHELL", "curl -f http://localhost:8080/health/live || exit 1"]
      interval    = 30
      timeout     = 5
      retries     = 3
      startPeriod = 60
    }
  }])
}

resource "aws_ecs_service" "findings_api" {
  name            = "findings-api"
  cluster         = aws_ecs_cluster.main.id
  task_definition = aws_ecs_task_definition.findings_api.arn
  desired_count   = 2
  launch_type     = "FARGATE"

  network_configuration {
    subnets          = aws_subnet.private[*].id
    security_groups  = [aws_security_group.ecs_tasks.id]
    assign_public_ip = false
  }

  load_balancer {
    target_group_arn = aws_lb_target_group.api.arn
    container_name   = "findings-api"
    container_port   = 8080
  }

  deployment_configuration {
    maximum_percent         = 200
    minimum_healthy_percent = 100
  }

  depends_on = [aws_lb_listener.http]
}

# Task Definition: Enrichment Worker
resource "aws_ecs_task_definition" "enrichment_worker" {
  family                   = "appsec-lab-worker-${var.environment}"
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = aws_iam_role.ecs_task_execution.arn

  container_definitions = jsonencode([{
    name      = "enrichment-worker"
    image     = "${aws_ecr_repository.enrichment_worker.repository_url}:latest"
    essential = true
    portMappings = [{
      containerPort = 8081
      protocol      = "tcp"
    }]
    environment = [
      { name = "APP_ENV", value = var.environment },
      { name = "SERVICE_NAME", value = "enrichment-worker" },
      { name = "LOG_LEVEL", value = "info" },
      { name = "ADMIN_HOST", value = "0.0.0.0" },
      { name = "ADMIN_PORT", value = "8081" },
      { name = "MONGO_DATABASE", value = "appsec" },
      { name = "RMQ_EXCHANGE", value = "appsec.findings" },
      { name = "RMQ_QUEUE_MAIN", value = "findings.enrichment.v1" },
      { name = "RMQ_QUEUE_DLQ", value = "findings.enrichment.dlq.v1" },
      { name = "RMQ_QUEUE_PROCESSED", value = "findings.processed.v1" },
      { name = "WORKER_PREFETCH", value = "8" },
      { name = "WORKER_MAX_RETRIES", value = "3" },
      { name = "WORKER_FAILURE_RATE", value = "0.0" },
      { name = "WORKER_PROCESSING_DELAY_MS", value = "0" },
      { name = "WORKER_FORCE_INVALID_SCHEMA", value = "false" },
    ]
    secrets = [
      { name = "MONGO_URI", valueFrom = "${aws_secretsmanager_secret.appsec.arn}:mongo_uri::" },
      { name = "RABBIT_URI", valueFrom = "${aws_secretsmanager_secret.appsec.arn}:rabbit_uri::" },
      { name = "OTLP_ENDPOINT", valueFrom = "${aws_secretsmanager_secret.appsec.arn}:otlp_endpoint::" },
    ]
    logConfiguration = {
      logDriver = "awslogs"
      options = {
        awslogs-group         = aws_cloudwatch_log_group.appsec.name
        awslogs-region        = var.aws_region
        awslogs-stream-prefix = "worker"
      }
    }
  }])
}

resource "aws_ecs_service" "enrichment_worker" {
  name            = "enrichment-worker"
  cluster         = aws_ecs_cluster.main.id
  task_definition = aws_ecs_task_definition.enrichment_worker.arn
  desired_count   = 2
  launch_type     = "FARGATE"

  network_configuration {
    subnets          = aws_subnet.private[*].id
    security_groups  = [aws_security_group.ecs_tasks.id]
    assign_public_ip = false
  }

  deployment_configuration {
    maximum_percent         = 200
    minimum_healthy_percent = 100
  }
}

# Task Definition: Dashboard
resource "aws_ecs_task_definition" "dashboard" {
  family                   = "appsec-lab-dashboard-${var.environment}"
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = aws_iam_role.ecs_task_execution.arn

  container_definitions = jsonencode([{
    name      = "dashboard"
    image     = "${aws_ecr_repository.dashboard.repository_url}:latest"
    essential = true
    portMappings = [{
      containerPort = 3000
      protocol      = "tcp"
    }]
    environment = [
      { name = "NODE_ENV", value = "production" },
      { name = "API_URL", value = "http://findings-api:8080" },
      { name = "PORT", value = "3000" },
    ]
    logConfiguration = {
      logDriver = "awslogs"
      options = {
        awslogs-group         = aws_cloudwatch_log_group.appsec.name
        awslogs-region        = var.aws_region
        awslogs-stream-prefix = "dashboard"
      }
    }
    healthCheck = {
      command     = ["CMD-SHELL", "curl -f http://localhost:3000/ || exit 1"]
      interval    = 30
      timeout     = 5
      retries     = 3
      startPeriod = 60
    }
  }])
}

resource "aws_ecs_service" "dashboard" {
  name            = "dashboard"
  cluster         = aws_ecs_cluster.main.id
  task_definition = aws_ecs_task_definition.dashboard.arn
  desired_count   = 2
  launch_type     = "FARGATE"

  network_configuration {
    subnets          = aws_subnet.private[*].id
    security_groups  = [aws_security_group.ecs_tasks.id]
    assign_public_ip = false
  }

  load_balancer {
    target_group_arn = aws_lb_target_group.dashboard.arn
    container_name   = "dashboard"
    container_port   = 3000
  }

  deployment_configuration {
    maximum_percent         = 200
    minimum_healthy_percent = 100
  }

  depends_on = [aws_lb_listener.http]
}

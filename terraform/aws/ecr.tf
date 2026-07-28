# ECR Repositories

resource "aws_ecr_repository" "findings_api" {
  name                 = "appsec-lab/findings-api"
  image_tag_mutability = "MUTABLE"

  image_scanning_configuration {
    scan_on_push = true
  }

  force_delete = true
}

resource "aws_ecr_repository" "enrichment_worker" {
  name                 = "appsec-lab/enrichment-worker"
  image_tag_mutability = "MUTABLE"

  image_scanning_configuration {
    scan_on_push = true
  }

  force_delete = true
}

resource "aws_ecr_repository" "dashboard" {
  name                 = "appsec-lab/dashboard"
  image_tag_mutability = "MUTABLE"

  image_scanning_configuration {
    scan_on_push = true
  }

  force_delete = true
}

# Lifecycle policy: keep last 30 images
resource "aws_ecr_lifecycle_policy" "findings_api" {
  repository = aws_ecr_repository.findings_api.name

  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Keep last 30 images"
      selection = {
        tagStatus   = "any"
        countType   = "imageCountMoreThan"
        countNumber = 30
      }
      action = {
        type = "expire"
      }
    }]
  })
}

resource "aws_ecr_lifecycle_policy" "enrichment_worker" {
  repository = aws_ecr_repository.enrichment_worker.name
  policy     = aws_ecr_lifecycle_policy.findings_api.policy
}

resource "aws_ecr_lifecycle_policy" "dashboard" {
  repository = aws_ecr_repository.dashboard.name
  policy     = aws_ecr_lifecycle_policy.findings_api.policy
}

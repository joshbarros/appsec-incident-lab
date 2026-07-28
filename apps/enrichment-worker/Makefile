# Per-service Makefile — placeholder.
include ../../Makefile
.PHONY: run-worker
run-worker: ## Run the Python worker locally (without Docker)
	uvicorn app.main:admin_app --host 0.0.0.0 --port 8081 &
	python -m app.main

# syntax=docker/dockerfile:1.7
# ---------- build stage ----------
FROM python:3.13-slim AS build
WORKDIR /src

# System deps for wheel builds (kept minimal).
RUN apt-get update && apt-get install -y --no-install-recommends \
    gcc \
    && rm -rf /var/lib/apt/lists/*

COPY pyproject.toml ./
COPY app ./app

# Install runtime + dev deps in one shot; we'll drop dev at runtime stage.
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install --no-cache-dir --upgrade pip && \
    pip install --no-cache-dir .[dev]

# ---------- runtime stage ----------
FROM python:3.13-slim
WORKDIR /app

# Non-root user.
RUN groupadd -r appsec && useradd -r -g appsec -u 10001 appsec

COPY --from=build /usr/local/lib/python3.13/site-packages /usr/local/lib/python3.13/site-packages
COPY --from=build /usr/local/bin /usr/local/bin
COPY app ./app

USER appsec:appsec
ENV PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    APP_ENV=local

EXPOSE 8081
ENTRYPOINT ["python", "-m", "app.runtime"]

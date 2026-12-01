# ---- runtime base ----
FROM python:3.12-slim AS base
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

# ---- test stage (used by CI: docker build --target test) ----
FROM base AS test
COPY requirements-dev.txt* ./
RUN pip install --no-cache-dir -r requirements-dev.txt 2>/dev/null || true
COPY . .
CMD ["pytest", "-v"]

# ---- production ----
FROM base AS production
COPY . .
CMD ["python", "-m", "src"]

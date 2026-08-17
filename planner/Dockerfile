FROM python:3.12-slim AS base

ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1
WORKDIR /service

COPY planner/requirements.txt ./requirements.txt
RUN pip install --no-cache-dir -r requirements.txt
COPY planner ./planner

FROM base AS test
RUN pip install --no-cache-dir -r planner/requirements-dev.txt
CMD ["python", "-m", "pytest", "-q", "planner/tests"]

FROM base AS runtime
RUN useradd --create-home --uid 10001 planner && chown -R planner:planner /service
USER planner

EXPOSE 8001
CMD ["uvicorn", "planner.app.main:app", "--host", "0.0.0.0", "--port", "8001"]

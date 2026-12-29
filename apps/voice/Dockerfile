# Build from apps/voice:  docker build apps/voice
FROM python:3.11-slim
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 PIP_NO_CACHE_DIR=1
WORKDIR /app

COPY requirements.txt .
RUN pip install -r requirements.txt

COPY main.py ./
COPY rcagentx_voice ./rcagentx_voice

RUN useradd --create-home --uid 10001 worker
USER worker
ARG RELEASE=dev
ENV RELEASE=$RELEASE

# The worker dials out to LiveKit; this port only answers health checks.
EXPOSE 8081
HEALTHCHECK --interval=15s --timeout=4s --start-period=30s --retries=3 \
  CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8081/', timeout=3)"]
CMD ["python", "main.py", "start"]

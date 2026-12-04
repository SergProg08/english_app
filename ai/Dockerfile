FROM python:3.13.3-slim-bookworm
ENV PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY worker ./worker
COPY tests ./tests
USER 65532:65532
CMD ["arq", "worker.settings.WorkerSettings"]

FROM python:3.13-slim

WORKDIR /app
COPY app.py .

RUN pip install --no-cache-dir flask==3.1.0

EXPOSE 5001
CMD ["python", "app.py"]

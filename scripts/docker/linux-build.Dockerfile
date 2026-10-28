FROM golang:1.27-trixie

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        pkg-config \
        gcc \
        libc6-dev \
        libgtk-4-dev \
        libwebkitgtk-6.0-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

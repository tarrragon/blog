FROM node:24-bookworm-slim

LABEL org.opencontainers.image.source=https://github.com/tarrragon/blog

ENV PLAYWRIGHT_BROWSERS_PATH=/ms-playwright

RUN apt-get update \
  && apt-get install -y --no-install-recommends git ca-certificates \
  && rm -rf /var/lib/apt/lists/*

WORKDIR /opt/deps
COPY package.json package-lock.json ./
RUN npm ci && npm cache clean --force
RUN npx playwright install --with-deps chromium \
  && rm -rf /var/lib/apt/lists/*

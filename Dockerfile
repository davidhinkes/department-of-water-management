# Department of Water Management: the web client plus a Go server that owns every game.
#
#   docker build -t dwm .
#   docker run --rm -p 8080:8080 -e ANTHROPIC_API_KEY=sk-ant-... -e DATABASE_URL=postgres://... dwm

# ---- client (TypeScript -> static files) ----
FROM node:22-alpine AS web
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY index.html tsconfig.json vite.config.ts ./
COPY src ./src
COPY public ./public
RUN npm run build

# ---- server (Go) ----
FROM golang:1.24-alpine AS server
ENV GOTOOLCHAIN=local
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /dwm .

# ---- runtime ----
FROM alpine:3.20
RUN adduser -D -H -u 10001 dwm
COPY --from=server /dwm /usr/local/bin/dwm
COPY --from=web /app/dist /srv/dwm
ENV PORT=8080 STATIC_DIR=/srv/dwm
USER dwm
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- http://127.0.0.1:8080/api/health >/dev/null || exit 1
ENTRYPOINT ["dwm"]

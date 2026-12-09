FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/orders ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/healthcheck ./cmd/healthcheck

FROM gcr.io/distroless/static-debian12:nonroot AS prod
COPY --from=builder --chown=nonroot:nonroot /out/orders /orders
COPY --from=builder --chown=nonroot:nonroot /out/healthcheck /healthcheck
USER nonroot
EXPOSE 4003
ENTRYPOINT ["/orders"]

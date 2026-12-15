# Go API server — one static binary on a distroless base.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/sfiq ./cmd/sfiq

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/sfiq /sfiq
# Inside the compose network only; the web container is the front door.
ENV HTTP_ADDR=0.0.0.0:8080
EXPOSE 8080
ENTRYPOINT ["/sfiq"]

FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/novatrial ./cmd/server
RUN mkdir -p /out/data && chmod 0770 /out/data

FROM gcr.io/distroless/base-debian12:nonroot
WORKDIR /app
COPY --from=build /out/novatrial /app/novatrial
COPY --from=build --chown=nonroot:nonroot /out/data /data
USER nonroot:nonroot
EXPOSE 8080
ENV NOVATRIAL_ADDRESS=:8080
ENV NOVATRIAL_DATABASE_PATH=/data/novatrial.db
VOLUME ["/data"]
ENTRYPOINT ["/app/novatrial"]

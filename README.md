# NovaTrial Control Plane

NovaTrial is a production-oriented backend for innovation-drug clinical trial operations. It coordinates protocol activation, research-site capacity, participant consent and enrollment, biospecimen custody, cold-chain shipment, laboratory quality review, and multi-reviewer cohort release.

## Runtime

- Go 1.22
- SQLite with versioned embedded migrations, foreign keys, WAL, and conditional updates
- Opaque server-side sessions with hashed tokens, expiry, logout revocation, and two business roles
- Persistent worker jobs with leases, retry backoff, cancellation, and restart recovery
- JSON HTTP API with stable error codes, request IDs, structured logging, panic recovery, and graceful shutdown

Copy the .env.example values into the process environment and run go run ./cmd/server. The service listens on :8080 by default. GET /healthz reports process liveness and GET /readyz verifies database readiness.

## Validation

Run make test, make race, make vet, and make build. Build the container with docker build -t novatrial-control-plane .; its default entry starts ./cmd/server and persists SQLite data below /data.

The bootstrap credentials are development defaults only. Override both role passwords in deployed environments. Session tokens and passwords are never logged or stored in plaintext.

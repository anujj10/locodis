# Locodis

LAN-friendly ephemeral room-based real-time file exchange app with a Go backend and a React frontend.

## Stack

- Backend: Go
- Frontend: React + Vite
- Delivery: The React production build is emitted into `internal/webui/static` and served by the Go server

## Local Development

Install frontend dependencies:

```bash
npm install
```

Run the Go API server:

```bash
go run ./cmd/locodis start
```

Run the React dev server in a second terminal:

```bash
npm run dev
```

The Vite dev server proxies `/api` and `/healthz` to the Go server on `http://localhost:8080`.

## Production Build

Build the frontend bundle:

```bash
npm run build
```

Then run the Go server:

```bash
go run ./cmd/locodis start
```

The service removes any previous runtime data on startup and stores all room data under `./runtime`.

## Distributed Install

Users can install prebuilt binaries with:

```bash
npm install -g locodis
locodis start
```

or via Homebrew:

```bash
brew tap anujj10/homebrew-locodis
brew install locodis
locodis start
```

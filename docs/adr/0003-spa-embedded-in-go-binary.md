# Web UI is a SPA embedded in the Go binary

The web UI is a React SPA (TanStack Router, shadcn/ui, Vite+, PWA) in `apps/web`, built and embedded into the Go server with `go:embed`, replacing the earlier plan of Go templates plus htmx. The owner wants an installable PWA and shadcn components; embedding keeps deployment to one binary and one container. The Dockerfile scaffolded for the web app is dropped in favour of a single multi-stage image (bun build, then go build).

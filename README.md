# Re::Rack

Rack Reservation app. See [`docs/DESIGN.md`](docs/DESIGN.md) for the
design and [`docs/ROADMAP.md`](docs/ROADMAP.md) for the plan.

## Run

```sh
cp .env.example .env   # then set POSTGRES_PASSWORD
docker compose up -d --build
curl localhost:2463/healthz   # {"status":"ok","db":"ok"}
```

The app serves the frontend and the API on `http://localhost:2463`.

## Testing

```sh
make test            # go vet + unit tests with coverage
make tools           # installs Gremlins v0.6.0 (github.com/go-gremlins/gremlins)
make test-mutation   # gremlins unleash; fails if any covered mutant lives
```

Gremlins only mutates code covered by tests, so its "Not covered" mutants point at code
without unit tests. CI (`.github/workflows/ci.yml`) runs both targets and the frontend
build on every push and pull request.

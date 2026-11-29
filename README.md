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

## API

Every entity of DESIGN §2 has the same JSON CRUD routes under `/api/v1/<resource>`:
`POST` (create), `GET` (list), `GET /{id}`, `PUT /{id}` (full replace), `DELETE /{id}`.

Resources: `buildings`, `floors`, `rooms`, `rack-spaces`, `tables`, `stock-areas`,
`power-sockets`, `racks`, `servers`, `equipment`, `non-rack-equipment`, `power-supplies`,
`projects`.

Containers with a single possible parent reference it by id (`building_id`, `floor_id`,
`room_id`). Items that can sit in several kinds of container use `parent_type` +
`parent_id`, e.g. a server: `{"parent_type": "rack", "parent_id": 3}` or
`{"parent_type": "stock-area", ...}`. Following these references with `GET` walks any item
up to its building.

```sh
curl -X POST localhost:2463/api/v1/buildings -d '{"name":"HQ"}'
curl -X POST localhost:2463/api/v1/floors -d '{"name":"F1","building_id":1}'
```

Errors return `{"error": "..."}` with `400` (malformed request), `404` (unknown id), `422`
(invalid field or container) or `409` (rack-space already holds a rack, or deleting a
container that still holds something).

## Testing

```sh
make test            # go vet + unit tests with coverage
make tools           # installs Gremlins v0.6.0 (github.com/go-gremlins/gremlins)
make test-mutation   # gremlins unleash; fails if any covered mutant lives
```

Gremlins only mutates code covered by tests, so its "Not covered" mutants point at code
without unit tests. CI (`.github/workflows/ci.yml`) runs both targets and the frontend
build on every push and pull request.

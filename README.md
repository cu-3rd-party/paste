# template-go-htmx

Todo app on Go (chi, xorm, `html/template`) + htmx + Tailwind. SQLite or PostgreSQL.

Requires Go 1.26+, Node.js 22+, make.

```sh
make build && ./template web   # http://localhost:3000
make watch                     # dev mode with rebuilds
make lint test test-sqlite     # lint, unit and integration tests
make test-e2e                  # Playwright (run `make playwright` once first)
docker compose up --build      # app + PostgreSQL
```

Config via env: `TEMPLATE_HTTP_ADDR` (`:3000`), `TEMPLATE_DB_TYPE` (`sqlite`|`postgres`), `TEMPLATE_DB_DSN` (`data/template.db`).

Architecture and conventions: [AGENTS.md](AGENTS.md).

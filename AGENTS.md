# AGENTS.md

Go-сервер (chi + xorm, html/template) + htmx:
раскладка по слоям, Makefile как единая точка входа, YAML-фикстуры, интеграционные тесты без сокета
и e2e на Playwright, запускаемые из Go. Сквозной пример — todo. Запуск — `README.md`.

## Раскладка

- `main.go`, `cmd/` — CLI (`urfave/cli/v3`): `web` (по умолчанию), `migrate`. `bindata.go` (тег `bindata`)
  встраивает `templates/` и `public/` в бинарь; без тега они читаются с диска (`TEMPLATE_STATIC_ROOT`),
  шаблоны перечитываются на каждый рендер.
- `models/<feature>/` — xorm-структура + функции доступа (`todo.List(ctx, …)`, `todo.Create(ctx, …)`),
  ошибки-типы с `Unwrap()` → `db.ErrNotExist` / `db.ErrInvalidArgument`. В пакете регистрация `db.RegisterModel`.
  Импорт в чужих пакетах — алиасом `todo_model` (importas).
- `models/db/` — движок, `GetEngine(ctx)`, `WithTx(ctx, fn)` (вложенные вызовы переиспользуют транзакцию).
- `models/migrations/` — версионные миграции, только добавлять в конец. Миграция объявляет свою копию структуры
  и не импортирует `models/*` (depguard).
- `models/fixtures/<table>.yml` — фикстуры для всех уровней тестов. `models/unittest/` — харнесс:
  `MainTest(m)` в `TestMain` каждого пакета, `PrepareTestDatabase(t)` в начале каждого теста,
  `AssertExistsAndLoadBean` / `AssertNotExistsBean` / `AssertCount` (xorm игнорирует bool-поля в условиях бина).
- `services/context/` — `*context.Context` для хендлеров: `Data`, `HTML(status, "todo/list")`, `IsHTMX()`,
  `Redirect` (303 или `HX-Redirect`), `NotFoundOrServerError` (404/422/500, тело — текст для тоста).
- `routers/web/web.go` — все маршруты; `routers/web/<feature>/` — хендлеры. Роутеры не трогают xorm (depguard).
  Мутации — POST (`/todos/{id}/toggle`, `/delete`, `/edit`), CSRF — `http.CrossOriginProtection`.
- `templates/` — `*.tmpl`, имя = путь без расширения. `base/head` + `base/footer`, фрагменты фичи рядом.
- `web_src/js` (TypeScript, webpack + esbuild) → `public/assets/js/index.js`; `web_src/css` (Tailwind 3) →
  `public/assets/css/index.css`. `web_src/js/htmx.ts` — конфиг htmx и тосты на ошибки ответа/сети.

## htmx-конвенции

- Каждая форма работает без JS (`method="post" action=…` → 303 обратно на список) и с htmx (`hx-post`,
  ответ — изменённый фрагмент). Ветвление — `ctx.IsHTMX()` (boosted-запросы считаются обычными).
- Ответ на мутацию: строка `todo/item` (или пусто — строка удаляется при `hx-swap="outerHTML"`) +
  счётчики `todo/counts` с `hx-swap-oob="true"`. Фильтр передаётся скрытым полем `filter`.
- Ошибки 4xx/5xx не свопаются (`htmx.config.responseHandling`), текст ответа показывается тостом.
- Навигация по фильтрам — `hx-boost`.

## Тесты (три уровня)

- Юнит: `make test-backend` (Go, все пакеты кроме `tests/…`), `make test-frontend` (vitest + happy-dom,
  `web_src/**/*.test.ts`).
- Интеграционные: `tests/integration/` — весь роутер в процессе через `httptest`; `NewRequest`,
  `NewRequestWithValues`, `AsHTMX`, `MakeRequest(t, req, status)`, `NewHTMLParser` (goquery).
  `make test-sqlite`, `make test-sqlite#TestTodoCreate`, `make test-pgsql` (`TEST_PGSQL_DSN`).
- E2E: `tests/e2e/*.test.e2e.ts`. `make test-e2e` / `make test-e2e#todo` — Go (`tests/e2e/e2e_test.go`)
  поднимает настоящий сервер на `localhost:3003` с фикстурами и запускает Playwright по файлу на сабтест.
  Фикстура `resetFixtures` в `utils_e2e.ts` перезагружает фикстуры перед каждым тестом через
  `POST /_test/reset-fixtures` (есть только в харнессе). Любая JS-ошибка на странице валит тест.
  `PLAYWRIGHT_PROJECT=firefox`; свой браузер — `PLAYWRIGHT_CHROMIUM_EXECUTABLE`.

## Конвенции

- Перед коммитом: `make fmt lint test test-sqlite` (CI: `make pr-go`, `make pr-frontend`, `test-pgsql`, `test-e2e`).
  Новые проверки добавлять в Makefile, не в workflow.
- Go: gofumpt, golangci-lint v2 (`.golangci.yml`), логирование — `log/slog`, `fmt.Print*` запрещён.
- Новая фича: миграция → `models/<f>/` + фикстура + тесты модели → хендлеры в `routers/web/<f>/` + маршруты →
  шаблоны → интеграционные тесты → e2e.
- npm-версии точные (`.npmrc save-exact`).

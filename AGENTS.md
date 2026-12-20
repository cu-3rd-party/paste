# AGENTS.md

Go-сервер (chi + xorm, html/template) + htmx:
раскладка по слоям, Makefile как единая точка входа, YAML-фикстуры, интеграционные тесты без сокета
и e2e на Playwright, запускаемые из Go. Сервис обмена кодом и файлами (paste.cu3rd.ru). Запуск — `README.md`.

## Предметная область

- `models/paste` — строка метаданных (slug, имя, тип, размер, язык, sha256 секрета автора, срок).
  Просроченная вставка не отдаётся сразу, строку и содержимое удаляет `Cleanup` раз в 10 минут (`cmd/web.go`).
- `modules/storage` — содержимое по ключу = slug: `Local` (каталог, тесты и локальный запуск) или `S3` (прод, холодное хранилище s3tg на Telegram).
  `unittest` перед каждым тестом копирует `models/fixtures/blobs/<slug>` в свежий каталог.
- `services/paste` — согласует строку и содержимое: создание (детект текста и языка), удаление, очистка.
- `modules/highlight` — chroma с CSS-классами, CSS вставляется только на страницу вставки.
- Безопасность отдачи: `/raw` показывает inline только текст (text/plain) и растровые картинки,
  всё остальное (HTML, SVG, PDF) — `application/octet-stream` + attachment; везде `nosniff` и CSP `sandbox`.
- curl отличается от браузера по `Accept` (нет `text/html`): ответ — ссылка текстом и `X-Paste-Owner`.

## Раскладка

- `main.go`, `cmd/` — CLI (`urfave/cli/v3`): `web` (по умолчанию), `migrate`. `bindata.go` (тег `bindata`)
  встраивает `templates/` и `public/` в бинарь; без тега они читаются с диска (`PASTE_STATIC_ROOT`),
  шаблоны перечитываются на каждый рендер.
- `models/<feature>/` — xorm-структура + функции доступа (`paste.GetBySlug(ctx, …)`, `paste.Create(ctx, …)`),
  ошибки-типы с `Unwrap()` → `db.ErrNotExist` / `db.ErrInvalidArgument`. В пакете регистрация `db.RegisterModel`.
  Импорт в чужих пакетах — алиасом `paste_model` (importas).
- `models/db/` — движок, `GetEngine(ctx)`, `WithTx(ctx, fn)` (вложенные вызовы переиспользуют транзакцию).
- `models/migrations/` — версионные миграции, только добавлять в конец. Миграция объявляет свою копию структуры
  и не импортирует `models/*` (depguard).
- `models/fixtures/<table>.yml` — фикстуры для всех уровней тестов. `models/unittest/` — харнесс:
  `MainTest(m)` в `TestMain` каждого пакета, `PrepareTestDatabase(t)` в начале каждого теста,
  `AssertExistsAndLoadBean` / `AssertNotExistsBean` / `AssertCount` (xorm игнорирует bool-поля в условиях бина).
- `services/context/` — `*context.Context` для хендлеров: `Data`, `HTML(status, "paste/view")`, `IsHTMX()`,
  `Redirect` (303 или `HX-Redirect`), `NotFoundOrServerError` (404/422/500, тело — текст для тоста).
- `routers/web/web.go` — все маршруты; `routers/web/<feature>/` — хендлеры. Роутеры не трогают xorm (depguard).
  Мутации — POST (`/`, `/{id}/delete`), CSRF — `http.CrossOriginProtection`.
- `templates/` — `*.tmpl`, имя = путь без расширения. `base/head` + `base/footer`, фрагменты фичи рядом.
- `web_src/js` (TypeScript, webpack + esbuild) → `public/assets/js/index.js`; `web_src/css` (Tailwind 3) →
  `public/assets/css/index.css`. `web_src/js/htmx.ts` — конфиг htmx и тосты на ошибки ответа/сети.

## htmx-конвенции

- Каждая форма работает без JS (`method="post" action=…` → 303 обратно на список) и с htmx (`hx-post`,
  ответ — изменённый фрагмент). Ветвление — `ctx.IsHTMX()` (boosted-запросы считаются обычными).
- Удаление из списка на `/` — `hx-post` со скрытым `from=list`, пустой ответ убирает строку (`hx-swap="outerHTML"`);
  со страницы вставки — редирект на `/`. Создание — обычная multipart-форма без htmx.
- Ошибки 4xx/5xx не свопаются (`htmx.config.responseHandling`), текст ответа показывается тостом.

## Тесты (три уровня)

- Юнит: `make test-backend` (Go, все пакеты кроме `tests/…`), `make test-frontend` (vitest + happy-dom,
  `web_src/**/*.test.ts`).
- Интеграционные: `tests/integration/` — весь роутер в процессе через `httptest`; `NewRequest`,
  `NewRequestWithValues`, `AsHTMX`, `MakeRequest(t, req, status)`, `NewHTMLParser` (goquery).
  `make test-sqlite`, `make test-sqlite#TestCreateFromCurl`, `make test-pgsql` (`TEST_PGSQL_DSN`).
- E2E: `tests/e2e/*.test.e2e.ts`. `make test-e2e` / `make test-e2e#paste` — Go (`tests/e2e/e2e_test.go`)
  поднимает настоящий сервер на `localhost:3003` с фикстурами и запускает Playwright по файлу на сабтест.
  Фикстура `resetFixtures` в `utils_e2e.ts` перезагружает фикстуры перед каждым тестом через
  `POST /_test/reset-fixtures` (есть только в харнессе). Любая JS-ошибка на странице валит тест.
  `PLAYWRIGHT_PROJECT=firefox`; свой браузер — `PLAYWRIGHT_CHROMIUM_EXECUTABLE`.

## Конвенции

- Перед коммитом: `make fmt lint test test-sqlite` (CI: `make pr-go`, `make pr-frontend`, `test-pgsql`, `test-e2e`).
  Новые проверки добавлять в Makefile, не в workflow.
- Go: gofumpt, golangci-lint v2 (`.golangci.yml`), логирование — `log/slog`, `fmt.Print*` запрещён.
- Тексты для пользователя — по-русски.
- Новая фича: миграция → `models/<f>/` + фикстура + тесты модели → хендлеры в `routers/web/<f>/` + маршруты →
  шаблоны → интеграционные тесты → e2e.
- npm-версии точные (`.npmrc save-exact`).

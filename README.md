# paste

Обмен кодом и файлами: https://paste.cu3rd.ru. Go (chi, xorm, `html/template`) + htmx + Tailwind,
сделан из [template-go-htmx](https://github.com/pxc1984/template-go-htmx).

- Текст или файл до 10 ГБ, срок хранения 1 час / 1 день / 1 неделя / 30 дней, вечных вставок нет.
- Подсветка синтаксиса на сервере (chroma), язык определяется по имени файла или по содержимому.
- Удалить вставку может только автор: секрет лежит в cookie `paste_owner` (или приходит curl'у в `X-Paste-Owner`).
- Метаданные в PostgreSQL, содержимое в S3. В проде это холодное хранилище s3tg
  (Telegram), бакет и ключ выдаёт self-service. Без S3 содержимое лежит в каталоге.

```sh
curl -F file=@main.go https://paste.cu3rd.ru
some-command | curl -F file=@- -F name=out.log -F expires=1d https://paste.cu3rd.ru
curl -d owner=СЕКРЕТ https://paste.cu3rd.ru/ID/delete
```

Маршруты: `GET /` форма и свои вставки, `POST /` создать (`content` или `file`, `name`, `expires`),
`GET /{id}` страница, `/{id}/raw` (текст и растровые картинки inline, остальное только скачиванием),
`/{id}/download`, `POST /{id}/delete`.

## Разработка

Нужны Go 1.26+, Node.js 22+, make.

```sh
make build && ./paste web     # http://localhost:3000, sqlite + data/blobs
make lint test test-sqlite    # линтеры, юнит- и интеграционные тесты
make test-pgsql               # на PostgreSQL (TEST_PGSQL_DSN)
make test-s3                  # хранилище на настоящем S3 (RustFS или MinIO, PASTE_TEST_S3_URL)
docker compose up --build     # приложение + PostgreSQL + RustFS
```

Переменные: `PASTE_HTTP_ADDR` (`:3000`), `PASTE_DB_TYPE` (`sqlite`|`postgres`), `PASTE_DB_DSN`,
`PASTE_MAX_SIZE` (байты, 10 ГБ), `PASTE_STORAGE_PATH` (`data/blobs`), `PASTE_S3_URL`, `PASTE_S3_ACCESS_KEY`,
`PASTE_S3_SECRET_KEY`, `PASTE_S3_BUCKET_NAME`, `PASTE_S3_REGION` (`us-east-1`),
`PASTE_COOKIE_SECURE` (`false` для http).

## Деплой

Self-service, проект `paste` (cu3rd/self-service `projects/paste.yaml`), окружение prod, приложение `web`.
Пуш в master → тесты → образ `git.cu3rd.ru/cu3rd/paste:<sha>` → PR доставки, который сливает self-service-service.

Архитектура и конвенции: [AGENTS.md](AGENTS.md).

#!/usr/bin/env bash
# Переименовывает шаблон: ./rename.sh MyProject github.com/me/myproject
#   github.com/pxc1984/template-go-htmx -> модуль Go
#   TEMPLATE_*  -> MYPROJECT_* (переменные окружения)
#   Template    -> MyProject (заголовок страницы)
#   template    -> myproject (бинарь, npm-пакет, БД, docker)
# html/template и каталог templates/ не трогаются.
set -euo pipefail

name="${1:?usage: ./rename.sh NewName (PascalCase) [go/module/path]}"
lower="$(echo "$name" | tr '[:upper:]' '[:lower:]')"
upper="$(echo "$name" | tr '[:lower:]' '[:upper:]')"
module="${2:-$lower}"
cd "$(dirname "$0")"

old_module='github.com/pxc1984/template-go-htmx'
files=$(git ls-files | grep -v -e '^rename.sh$' -e '^package-lock.json$' -e '^go.sum$')

# shellcheck disable=SC2086
sed -i \
    -e "s#${old_module}#${module}#g" \
    -e "s/TEMPLATE_/${upper}_/g" \
    $files

# короткое имя "template" — только в известных местах, чтобы не задеть html/template
sed -i -e "s/\btemplate\b/${lower}/g" \
    Makefile Dockerfile .dockerignore .gitignore .air.toml docker-compose.yml package.json
sed -i -e "s/Name:  \"template\"/Name:  \"${lower}\"/" cmd/main.go
sed -i -e "s#data/template.db#data/${lower}.db#" modules/setting/setting.go
sed -i -e "s/\"template-test-\"/\"${lower}-test-\"/" models/unittest/unittest.go
sed -i -e "s/ - Template</ - ${name}</; s/}}Template</}}${name}</" templates/base/head.tmpl
sed -i -e "s/\"name\": \"template\"/\"name\": \"${lower}\"/" package-lock.json

go mod tidy >/dev/null 2>&1 || true
echo "Renamed to ${name} (module ${module}). Check 'git diff', then delete rename.sh."

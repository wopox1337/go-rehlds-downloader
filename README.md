# ReHLDS Downloader

Утилита для автоматической загрузки последних релизов компонентов экосистемы ReHLDS с GitHub.

Поддерживаемые компоненты: **ReHLDS**, **ReGameDLL**, **Metamod-R**, **ReAPI**, **ReSemiclip**, **ReUnion**, **ReChecker**.

## Требования

- **Go 1.22+**
- Доступ в интернет (GitHub API и CDN загрузок)
- Терминал с поддержкой ANSI-цветов (для TUI-режима)

Опционально:

- `GITHUB_TOKEN` — персональный токен GitHub для повышенных лимитов API (без токена — 60 запросов/час с одного IP)

## Быстрый старт

```bash
# Клонировать репозиторий и перейти в каталог
cd golang-rehlds-downloader

# Скачать зависимости
go mod download

# Собрать бинарник для текущей ОС
make build
# или
go build -o bin/go-rehlds-downloader ./cmd/downloader/
```

После сборки появится бинарник `bin/go-rehlds-downloader`.

## Запуск

Программа работает в двух режимах в одном бинарнике:

| Режим | Как запустить | Описание |
|-------|---------------|----------|
| **TUI** | `./bin/go-rehlds-downloader` | Интерактивный интерфейс (по умолчанию) |
| **CLI** | `./bin/go-rehlds-downloader --all` | Консольный режим, любые аргументы/флаги |

### TUI-режим (интерактивный)

```bash
./bin/go-rehlds-downloader
# или
make tui
```

**Управление:**

Интерфейс разбит на 4 шага (табы сверху): **1 Select → 2 Confirm → 3 Download → 4 Done**.

| Клавиша | Действие |
|---------|----------|
| `↑` / `↓` или `j` / `k` | Перемещение по списку (шаг 1) |
| `Space` | Выбрать / снять выбор компонента |
| `Enter` | Перейти к подтверждению (шаг 1) / начать загрузку (шаг 2) |
| `Esc` / `Backspace` | Назад (шаг 2) |
| `?` | Полная справка по клавишам |
| `q` / `Ctrl+C` | Выход |
| Любая клавиша | Выход на финальном экране (шаг 4) |

Мышь поддерживается в терминалах с mouse reporting (iTerm2, kitty, WezTerm, Alacritty, Windows Terminal, Cursor/VSCode): прокрутка колесом и клик по строке переключают выбор.

Если список компонентов не помещается по высоте окна, под таблицей появляется подсказка со стрелками (`▲ N above · ▼ N below`) — список можно прокручивать `↑/↓`, `j/k` или колесом мыши.

Во время загрузки отображаются progress bar'ы для каждого компонента.

Каталог загрузки фиксирован и берётся из конфигурации компонентов (`./rehlds_output/` по умолчанию), изменить его в TUI нельзя.

### CLI-режим (автоматизация)

```bash
# Справка
./bin/go-rehlds-downloader --help

# Список доступных компонентов
./bin/go-rehlds-downloader --list

# Скачать все компоненты
./bin/go-rehlds-downloader --all

# Скачать выбранные (id через запятую)
./bin/go-rehlds-downloader --component rehlds,reapi,metamod_r

# Указать каталог для сохранения
./bin/go-rehlds-downloader --all --output ./my_server

# Скачать один компонент (быстрый smoke-test)
./bin/go-rehlds-downloader --component reapi --output ./rehlds_output
```

**ID компонентов** (для флага `--component`):

| ID | Компонент | GitHub |
|----|-----------|--------|
| `rehlds` | ReHLDS | rehlds/ReHLDS |
| `regamedll` | ReGameDLL | rehlds/ReGameDLL_CS |
| `metamod_r` | Metamod-R | rehlds/Metamod-R |
| `reapi` | ReAPI | rehlds/ReAPI |
| `resemiclip` | ReSemiclip | rehlds/ReSemiclip |
| `reunion` | ReUnion | rehlds/ReUnion |
| `rechecker` | ReChecker | rehlds/ReChecker |

### Переменные окружения

```bash
# Опционально: токен GitHub (Settings → Developer settings → Personal access tokens)
export GITHUB_TOKEN=ghp_xxxxxxxxxxxx

./bin/go-rehlds-downloader --all
```

## Логирование

Все запуски пишут подробный лог в файл **`downloader.log`** в текущем каталоге. Файл перезаписывается при каждом запуске программы.

Уровень логирования настраивается флагом `--log-level` или переменной окружения `LOG_LEVEL`:

```bash
# Уровни: debug, info (по умолчанию), warn, error
./bin/go-rehlds-downloader --log-level=debug
LOG_LEVEL=debug ./bin/go-rehlds-downloader
```

- `debug` — максимально подробный вывод (запросы к API, прогресс по каждому байту, переходы экранов TUI)
- `info` — основные события (старт, выбор компонентов, загрузка, результаты)
- `warn` — только предупреждения (например, отсутствие `GITHUB_TOKEN`)
- `error` — только ошибки

## Тестирование

### Unit-тесты

```bash
make test
# или
go test ./...
```

С verbose-выводом:

```bash
go test -v ./...
```

### Ручная проверка (smoke test)

Минимальная проверка без скачивания всех компонентов:

```bash
# 1. Сборка
make build

# 2. Список компонентов (без сети к CDN, только инициализация)
./bin/go-rehlds-downloader --list

# 3. Загрузка одного небольшого компонента (~400 KB)
./bin/go-rehlds-downloader --component reapi --output ./rehlds_output

# 4. Проверить результат
ls -lh ./rehlds_output/
# Ожидается файл вида: reapi-bin-5.29.0.358.zip
```

Полная проверка параллельной загрузки:

```bash
./bin/go-rehlds-downloader --all --output ./rehlds_output
ls -lh ./rehlds_output/
```

Очистка после тестов:

```bash
make clean
```

### Проверка TUI

TUI требует интерактивный терминал — запускайте напрямую в iTerm/Terminal/Cursor terminal:

```bash
./bin/go-rehlds-downloader
```

Выберите 1–2 компонента пробелом, нажмите `Enter` (переход к подтверждению), снова `Enter` — загрузка начнётся.

## Куда сохраняются файлы

По умолчанию архивы складываются в `./rehlds_output/`.

Скачиваются только **бинарные** zip-архивы (`*-bin-*.zip`), debug-сборки (`.7z`) и подписи (`.asc`) игнорируются.

Пример результата:

```
rehlds_output/
├── rehlds-bin-3.15.0.896.zip
├── regamedll-bin-5.28.0.756.zip
├── metamod-r-bin-1.3.0.149.zip
└── reapi-bin-5.29.0.358.zip
```

## Кросс-компиляция и релиз

Статические бинарники без CGO (`CGO_ENABLED=0`).

Одной командой собираются все 5 релизных файлов в `dist/`:

```bash
make release
```

Результат:

```
dist/
├── go-rehlds-downloader_linux_amd64
├── go-rehlds-downloader_windows_amd64.exe
├── go-rehlds-downloader_windows_386.exe
├── go-rehlds-downloader_darwin_amd64
└── go-rehlds-downloader_darwin_arm64
```

Или по платформам:

```bash
make build-linux     # Linux amd64
make build-windows   # Windows amd64 + 386
make build-darwin    # macOS Intel + Apple Silicon
```

Или вручную (имя файла по конвенции `{app}_{GOOS}_{GOARCH}`, для Windows — с `.exe`):

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o dist/go-rehlds-downloader_linux_amd64 ./cmd/downloader/
```

CI-сборка и прикрепление артефактов к GitHub Release происходит автоматически при создании git-тега (`v*`) — см. `.github/workflows/release.yml`.

## Архитектура

```
cmd/downloader/          — точка входа
internal/
  domain/                — сущности и порты (чистый слой)
  usecase/               — CQS: commands + queries
  infrastructure/        — GitHub API, filesystem, config
  presentation/
    cli/                 — консольный режим
    tui/                 — bubbletea интерфейс
configs/components.json  — список компонентов (источник правды)
```

Список компонентов встроен в бинарник через `go:embed` из `internal/infrastructure/config/components.json`.
При изменении списка — обновите оба файла: `configs/components.json` и embedded-копию, затем пересоберите.

## Troubleshooting

**`GitHub API returned 403` / rate limit**

```bash
export GITHUB_TOKEN=your_token_here
```

**TUI не отображается корректно**

Убедитесь, что терминал поддерживает UTF-8 и true color. Запускайте в полноразмерном окне терминала.

**Не работают клики/прокрутка мышью**

Мышь работает только в терминалах с mouse reporting (iTerm2, kitty, WezTerm, Alacritty, Windows Terminal, Cursor/VSCode). Стандартный `Terminal.app` на macOS не передаёт события колеса — используйте iTerm2 или клавиатуру (`↑/↓`, `Space`).

**Прерванная загрузка (Ctrl+C)**

Незавершённые файлы с суффиксом `.part` удаляются автоматически при получении сигнала прерывания.

**`unknown component "..."`**

Посмотрите допустимые id: `./bin/go-rehlds-downloader --list`

## Make-цели

| Команда | Описание |
|---------|----------|
| `make build` | Собрать `./bin/go-rehlds-downloader` для текущей ОС |
| `make run` | Собрать и запустить TUI |
| `make tui` | То же, что `make run` |
| `make cli` | Собрать и скачать все (`--all`) |
| `make test` | Запустить unit-тесты |
| `make release` | Собрать все 5 релизных бинарников в `dist/` |
| `make clean` | Удалить `bin/`, `dist/`, бинарник `downloader`, логи, `rehlds_output/` и кэш |

## Лицензия

MIT (или укажите свою лицензию при публикации репозитория).

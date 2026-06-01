# mt — Тюнер Go runtime

[![Go Version](https://img.shields.io/github/go-mod/go-version/turkprogrammer/mt)](https://go.dev/)

## Описание

mt — CLI-утилита для тонкой настройки Go runtime. Управляет параметрами GOGC, GOMEMLIMIT, GOMAXPROCS, debug.SetGCPercent и SetPanicOnFault.

**Баланс:** производительность ↔ потребление памяти ↔ задержка сборщика мусора ↔ нагрузка на CPU.

**Главное преимущество:** анализирует логи GODEBUG=gctrace=1 и pprof heap-профили, моделирует разные значения GOGC и показывает результат в виде: «GOGC=50 → heap -30%, CPU +8%, p99 латентность -15ms».

## Установка

### Из исходников

```bash
go install github.com/turkprogrammer/mt/cmd/mt@latest
```

### Сборка из репозитория

```bash
git clone https://github.com/turkprogrammer/mt.git
cd mt
go build -o bin/mt ./cmd/mt
```

### Сборка с версией

```bash
go build -ldflags "-X main.version=1.0.0 \
  -X main.commit=$(git rev-parse --short HEAD) \
  -X main.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -o bin/mt ./cmd/mt
```

## Быстрый старт

```bash
# Показать текущую конфигурацию
mt config

# Применить настройки из mt.yaml
mt tune

# Применить настройки через флаги
mt tune --gogc 50 --gome-mlimit 4GiB

# Проанализировать gctrace лог
mt analyze gctrace.log

# Симулировать разные GOGC
mt simulate gctrace.log --gogc 50,100,200
```

## Команды

| Команда | Описание |
|---------|----------|
| `mt tune` | Применить настройки Go runtime |
| `mt analyze <файл>` | Анализ gctrace/pprof |
| `mt simulate <файл>` | Симуляция GOGC с trade-off |
| `mt config` | Текущая конфигурация |
| `mt version` | Версия |

## Конфигурация

Конфигурация загружается из файла `mt.yaml` в текущей директории или `$HOME/mt.yaml`.

### Порядок приоритетов

1. Флаги командной строки (наивысший)
2. Конфигурационный файл
3. Значения по умолчанию

### Пример mt.yaml

```yaml
# Целевая загрузка heap (в процентах)
# 100 = стандартное поведение, 50 = heap в 1.5x, 200 = heap в 3x
# -1 = отключить GC
gogc: 100

# Ограничение памяти Go runtime
# Примеры: "4GiB", "2048MB", "2147483648" (байты)
gome-mlimit: ""

# Максимальное количество процессоров (GOMAXPROCS)
# 0 = автоматически (NumCPU)
goma-xprocs: 0

# Процент heap перед GC (синоним GOGC)
# 0 = не менять
gc-percent: 0

# Вызывать panic при fault
panic-on-fault: false

# Уровень логирования
log-level: info
```

## Флаги

### tune

| Флаг | Описание | По умолчанию |
|------|----------|--------------|
| `--gogc` | Целевая загрузка heap (в процентах, -1 = отключить GC) | `100` |
| `--gome-mlimit` | Ограничение памяти (например 4GiB, 2048MB) | `""` |
| `--gomax-procs` | Максимальное количество процессоров (0 = авто) | `0` |
| `--gc-percent` | Процент heap перед GC (синоним GOGC) | `0` |
| `--panic-on-fault` | Вызывать panic при fault | `false` |

### analyze

| Флаг | Описание | По умолчанию |
|------|----------|--------------|
| `--format` | Формат входных данных (gctrace, pprof) | `gctrace` |
| `-o, --output` | Формат вывода (table, json) | `table` |

### simulate

| Флаг | Описание | По умолчанию |
|------|----------|--------------|
| `--format` | Формат входных данных (gctrace, pprof) | `gctrace` |
| `--gogc` | Значения GOGC через запятую | `50,100,200,400` |
| `-o, --output` | Формат вывода (table, json) | `table` |

## Руководство по использованию

### Шаг 1: Проверить текущую конфигурацию

```bash
mt config
```

Покажет текущие значения GOGC, GOMEMLIMIT, GOMAXPROCS и статистику памяти. Это отправная точка — вы узнаёте, с чем работаете.

### Шаг 2: Собрать данные профилирования

Выберите один из двух способов в зависимости от того, что доступно:

**Вариант A — лог gctrace** (проще, не требует изменений в коде):

```bash
GODEBUG=gctrace=1 ./myapp 2> gctrace.log
```

Запустите приложение под нагрузкой, затем остановите. Лог будет содержать строки вида:

```
gc 1 @0.010s 2%: 0.023+1.2+0.012 ms clock, 0.18+0.91/1.1/0.036+0.098 ms cpu, 4->4->2 MB, 5 MB goal, 8 P
```

**Вариант B — pprof heap-профиль** (точнее, но требует подключения `net/http/pprof`):

```bash
go tool pprof http://localhost:6060/debug/pprof/heap > heap.pprof
```

### Шаг 3: Проанализировать данные

```bash
# Анализ gctrace
mt analyze gctrace.log

# Анализ pprof
mt analyze heap.pprof --format pprof

# Вывод в JSON (для автоматизации)
mt analyze gctrace.log --output json
```

Инструмент покажет: количество сборок, общее время GC, среднюю и максимальную паузу, средний и максимальный heap.

### Шаг 4: Симулировать разные GOGC

```bash
# Значения по умолчанию: 50, 100, 200, 400
mt simulate gctrace.log

# Пользовательские значения
mt simulate gctrace.log --gogc 25,50,100,200,400,800

# На основе pprof
mt simulate heap.pprof --format pprof
```

Таблица показывает для каждого GOGC: размер heap, нагрузку на CPU, частоту сборок, p99-задержку и описание компромисса.

**Пример вывода:**

```
GOGC   Heap (MB)  Нагрузка CPU  Частота GC  Задержка p99 (мс)  Компромисс
25     12.5       +15.2%        3.80x       1.2                 -50% heap, +15% CPU, минимальная задержка
50     18.8       +8.1%         2.50x       2.4                 -25% heap, +8% CPU, минимальная задержка
100    25.0       +0.0%         1.00x       4.8                 baseline
200    37.5       -4.2%         0.50x       9.6                 +50% heap, -4% CPU, повышенная задержка
400    62.5       -6.8%         0.25x       19.2                +150% heap, -7% CPU, высокая задержка
```

### Шаг 5: Применить настройки

```bash
# Через флаги (временно, до перезапуска)
mt tune --gogc 50 --gome-mlimit 4GiB

# Через конфиг (постоянно)
cat > mt.yaml <<EOF
gogc: 50
gome-mlimit: 4GiB
gomax-procs: 4
EOF
mt tune
```

### Шаг 6: Проверить результат

```bash
mt config
```

Убедитесь, что параметры применились. Затем соберите новый профиль и повторите анализ (шаги 2–3), чтобы проверить результат.

### Типичные сценарии

| Задача | Команда |
|--------|---------|
| Уменьшить потребление памяти | `mt simulate gctrace.log --gogc 25,50,100` → выбрать GOGC < 100 |
| Снизить задержку сборщика мусора | `mt simulate gctrace.log --gogc 200,400,800` → выбрать GOGC > 100 |
| Ограничить память в контейнере | `mt tune --gome-mlimit 80% от лимита контейнера` |
| Эксперимент с GOMAXPROCS | `mt tune --gomax-procs 2` → измерить латентность |
| Автоматизация в CI | `mt analyze gctrace.log --output json` → парсить JSON |

## Лицензия

MIT

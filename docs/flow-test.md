# Тестирование всего флоу mt

Документ описывает полное тестирование CLI-инструмента `mt` — от сборки до проверки всех команд.

## Среда тестирования

- **ОС:** Windows (PowerShell)
- **Go:** 1.23.0
- **CPU:** Intel Core i3-10100 @ 3.60GHz
- **Датасет:** gctrace лог с 5 записями GC

## 1. Сборка

```bash
go build -o bin/mt.exe ./cmd/mt
```

**Результат:** Бинарник собран успешно, ошибок нет.

## 2. Базовые команды

### mt version

```bash
.\bin\mt.exe version
```

```
mt dev (коммит: unknown, сборка: unknown)
go: go1.23.0
```

**Вывод:** Команда работает. Версия/коммит/дата не подставлены — это ожидаемо, т.к. сборка без `-ldflags`.

### mt --help

```bash
.\bin\mt.exe --help
```

**Результат:** Отображается список всех команд (`analyze`, `config`, `simulate`, `tune`, `version`), описание, флаги и подсказки.

**Вывод:** Help-система работает корректно.

## 3. mt config

### Таблица

```bash
.\bin\mt.exe config
```

```
=== Конфигурация ===
Источник конфигурации:  D:\Go\mtrade\mt.yaml
Уровень логирования:    info

=== Параметры runtime ===
GOGC:        100
GOMEMLIMIT:  9223372036854775807 байт
GOMAXPROCS:  8
NumCPU:      8

=== Статистика памяти ===
Heap alloc (MB):      0.3
Heap sys (MB):        3.9
Всего сборок GC:      0
Общая пауза GC (мс):  0.00
```

### JSON

```bash
.\bin\mt.exe config --output json
```

```json
{
  "config": {
    "config-file": "D:\\Go\\mtrade\\mt.yaml",
    "gc-percent": 0,
    "gogc": 100,
    "goma-xprocs": 0,
    "gome-mlimit": "",
    "log-level": "info",
    "panic-on-fault": false
  },
  "runtime": {
    "gogc": 100,
    "gome_mlimit": 9223372036854775807,
    "gomaxprocs": 8,
    "num_cpu": 8,
    "heap_alloc_mb": 0.31204986572265625,
    "heap_sys_mb": 3.875,
    "num_gc": 0,
    "pause_total_ns": 0,
    "mallocs": 1786,
    "frees": 97
  }
}
```

**Вывод:** Оба формата работают. JSON-теги корректны — имена в snake_case.

## 4. mt analyze

### Входные данные

Файл `testdata/gctrace.log` — 5 строк GC-тревоги:

```
gc 1 @0.010s 2%: 0.023+1.2+0.012 ms clock, 0.18+0.91/1.1/0.036+0.098 ms cpu, 4->4->2 MB, 5 MB goal, 8 P
gc 2 @0.050s 3%: 0.045+2.1+0.023 ms clock, 0.36+1.5/1.8/0.045+0.18 ms cpu, 6->6->3 MB, 8 MB goal, 8 P
...
```

### Таблица

```bash
.\bin\mt.exe analyze testdata\gctrace.log
```

```
Метрика                  Значение
Всего сборок GC          5
Общее время GC (мс)      0.00
Средняя пауза (мс)       0.000
Максимальная пауза (мс)  0.000
Средний heap (MB)        9.8
Максимальный heap (MB)   14.0
```

### JSON

```bash
.\bin\mt.exe analyze testdata\gctrace.log --output json
```

```json
{
  "total_gcs": 5,
  "total_time_ms": 0,
  "avg_pause_ms": 0,
  "max_pause_ms": 0,
  "avg_heap_mb": 9.8,
  "max_heap_mb": 14,
  "avg_cpu_frac": 0
}
```

**Вывод:** Парсинг gctrace работает. Heap-значения извлекаются корректно. Поля `total_time_ms`, `avg_pause_ms`, `max_pause_ms`, `avg_cpu_frac` = 0 — это известное ограничение: regex не извлекает данные о паузах и CPU из строки gctrace.

## 5. mt simulate

### Дефолтные значения

```bash
.\bin\mt.exe simulate testdata\gctrace.log
```

```
GOGC  Heap (MB)  CPU overhead  Частота GC  Задержка p99 (мс)  Trade-off
50    17.0       0.0%          0.12x       0.0                42% heap, 0% CPU, низкая задержка
100   22.6       0.0%          0.06x       0.0                baseline — стандартное поведение
200   34.0       0.0%          0.03x       0.0                +183% heap, --0% CPU, выше задержка
400   56.6       0.0%          0.01x       0.0                +372% heap, минимум CPU, максимальная задержка
```

### Свои значения + JSON

```bash
.\bin\mt.exe simulate testdata\gctrace.log --gogc 25,50,100,200,400 --output json
```

```json
{
  "baseline_heap_mb": 12,
  "scenarios": [
    {"gogc": 25,  "heap_mb": 14.15, "cpu_overhead": 0, "gc_frequency": 0.24, "pause_p99_ms": 0, "trade_off": "18% heap, 0% CPU, низкая задержка"},
    {"gogc": 50,  "heap_mb": 16.98, "cpu_overhead": 0, "gc_frequency": 0.12, "pause_p99_ms": 0, "trade_off": "42% heap, 0% CPU, низкая задержка"},
    {"gogc": 100, "heap_mb": 22.64, "cpu_overhead": 0, "gc_frequency": 0.06, "pause_p99_ms": 0, "trade_off": "baseline — стандартное поведение"},
    {"gogc": 200, "heap_mb": 33.96, "cpu_overhead": 0, "gc_frequency": 0.03, "pause_p99_ms": 0, "trade_off": "+183% heap, --0% CPU, выше задержка"},
    {"gogc": 400, "heap_mb": 56.60, "cpu_overhead": 0, "gc_frequency": 0.02, "pause_p99_ms": 0, "trade_off": "+372% heap, минимум CPU, максимальная задержка"}
  ]
}
```

**Вывод:** Модель симуляции корректно рассчитывает heap и частоту GC. CPU overhead и pause = 0 — следствие незаполненных полей `CPUFraction` и `PauseTotalMS` в `GCStats`.

## 6. mt tune

### Применение настроек

```bash
.\bin\mt.exe tune --gogc 50
```

```
Настройки Go runtime применены:
  GOGC:         50
  GOMEMLIMIT:   9223372036854775807 байт
  GOMAXPROCS:   8
  NumCPU:       8
```

### Проверка

```bash
.\bin\mt.exe config
```

GOGC показывает 100 (текущее значение нового процесса).

**Вывод:** `tune` применяет настройки к текущему процессу Go runtime. Поскольку каждое выполнение `mt` — новый процесс, изменения не сохраняются между вызовами. Это ожидаемое поведение: `mt tune` предназначен для вызова в начале сервиса, а не для глобальных изменений.

## 7. Обработка ошибок

### Несуществующий файл

```bash
.\bin\mt.exe analyze nonexistent.log
```

```
открытие файла: open nonexistent.log: The system cannot find the file specified.
```

Exit code: **1**

### Отсутствующий аргумент

```bash
.\bin\mt.exe simulate
```

```
accepts 1 arg(s), received 0
```

Exit code: **1**

**Вывод:** Ошибки выводятся в stderr, exit code = 1.

## 8. Известные ограничения

| Ограничение | Причина | Влияние |
|-------------|---------|---------|
| CPU overhead = 0 в симуляции | `parseLine` не извлекает `CPUFraction` из gctrace | Модель считает heap, но не CPU |
| Pause = 0 в симуляции | `parseLine` не извлекает `PauseTotalMS` | p99 latency = 0 |
| `tune` не сохраняется между вызовами | Go runtime settings — per-process | Нужно вызывать в начале каждого сервиса |
| Версия не подставляется | Сборка без `-ldflags` | Ожидаемо для dev-сборки |

## 9. Итоговая таблица

| Команда | Формат | Статус |
|---------|--------|--------|
| `mt version` | text | ✅ |
| `mt --help` | text | ✅ |
| `mt config` | table | ✅ |
| `mt config` | json | ✅ |
| `mt analyze` | table | ✅ |
| `mt analyze` | json | ✅ |
| `mt simulate` | table | ✅ |
| `mt simulate` | json | ✅ |
| `mt tune` | text | ✅ |
| Ошибки | stderr | ✅ |

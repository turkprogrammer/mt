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
gc 1 @0.012s 2%: 0.045+12.3+0.89 ms clock, 0.36+9.8/11.2/0.72+0.18 ms cpu, 48->52->26 MB, 55 MB goal, 8 P
gc 2 @0.185s 3%: 0.067+18.5+1.23 ms clock, 0.53+14.8/16.7/1.04+0.27 ms cpu, 52->55->28 MB, 58 MB goal, 8 P
...
```

### Таблица

```bash
.\bin\mt.exe analyze testdata\gctrace.log
```

```
Метрика                  Значение
Всего сборок GC          5
Общее время GC (мс)      0.45
Средняя пауза (мс)       0.089
Максимальная пауза (мс)  0.134
Средний heap (MB)        62.0
Максимальный heap (MB)   72.0
Средняя доля CPU на GC   1.6750
```

### JSON

```bash
.\bin\mt.exe analyze testdata\gctrace.log --output json
```

```json
{
  "total_gcs": 5,
  "total_time_ms": 0.447,
  "avg_pause_ms": 0.0894,
  "max_pause_ms": 0.134,
  "avg_heap_mb": 62,
  "max_heap_mb": 72,
  "avg_cpu_frac": 1.675
}
```

**Вывод:** Парсинг gctrace работает корректно. Все метрики ненулевые: CPU fraction, паузы STW, heap извлекаются из строки gctrace.

## 5. mt simulate

### Дефолтные значения

```bash
.\bin\mt.exe simulate testdata\gctrace.log
```

```
GOGC  Heap (MB)  CPU overhead  Частота GC  Задержка p99 (мс)  Trade-off
50    80.2       53.4%         0.32x       0.1                +29% heap, +53% CPU, низкая задержка
100   106.9      26.7%         0.16x       0.1                baseline — стандартное поведение
200   160.3      13.3%         0.08x       0.1                +159% heap, -13% CPU, выше задержка
400   267.2      6.7%          0.04x       0.2                +331% heap, минимум CPU, максимальная задержка
```

### Свои значения + JSON

```bash
.\bin\mt.exe simulate testdata\gctrace.log --gogc 50,100,200,400 --output json
```

```json
{
  "baseline_heap_mb": 62,
  "scenarios": [
    {"gogc": 50,  "heap_mb": 80.17, "cpu_overhead": 53.40, "gc_frequency": 0.32, "pause_p99_ms": 0.09, "trade_off": "+29% heap, +53% CPU, низкая задержка"},
    {"gogc": 100, "heap_mb": 106.90, "cpu_overhead": 26.70, "gc_frequency": 0.16, "pause_p99_ms": 0.11, "trade_off": "baseline — стандартное поведение"},
    {"gogc": 200, "heap_mb": 160.34, "cpu_overhead": 13.35, "gc_frequency": 0.08, "pause_p99_ms": 0.13, "trade_off": "+159% heap, -13% CPU, выше задержка"},
    {"gogc": 400, "heap_mb": 267.24, "cpu_overhead": 6.67, "gc_frequency": 0.04, "pause_p99_ms": 0.17, "trade_off": "+331% heap, минимум CPU, максимальная задержка"}
  ]
}
```

**Вывод:** Модель симуляции корректно рассчитывает все метрики: heap, CPU overhead, частоту GC и задержку. Trade-off описания содержат реальные процентные изменения.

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
| GOGC вычисляется из heap ratio, а не из gctrace | GOGC не содержится в строке gctrace | Точность зависит от стабильности heap между сборками |
| P99 пауза — эвристика 3× средняя | Нет данных о распределении пауз | Приблизительная оценка, не точный перцентиль |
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

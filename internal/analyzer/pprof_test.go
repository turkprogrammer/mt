// Package analyzer тестирование парсера pprof heap профилей.
//
// Тесты покрывают:
//   - Разбор pprof heap профиля в текстовом формате
//   - Конвертацию байт в MB и наносекунд в ms
//   - Обработку комментариев и пустых строк
//   - Пропуск неизвестных полей
//   - Защиту от переполнения uint32 (NumGC)
//   - Вспомогательные функции: parseBytesToMB, parseNSToMS, parseUint64
package analyzer

import (
	"strings"
	"testing"
)

// TestParsePprofHeap проверяет разбор pprof heap профиля с разным содержимым.
//
// Формат pprof heap (текстовый):
//
//	key: value
//
// Поддерживаемые ключи (все значения в байтах, конвертируются в MB):
//   - heap_alloc, heap_sys, heap_idle, heap_inuse, heap_released
//   - heap_objects (целое число)
//   - total_alloc, alloc, free
//   - stack_inuse, stack_sys
//   - mspan_inuse, mcache_inuse
//   - gc_sys, other_sys, next_gc
//   - pause_total (наносекунды → ms)
//   - num_gc (целое число, uint32)
//
// Оптимизация: строка разбирается один раз через strings.IndexByte(':'),
// затем значение передаётся напрямую в parseBytesToMB/parseNSToMS/parseUint64.
func TestParsePprofHeap(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
		check   func(t *testing.T, p *HeapProfile)
	}{
		{
			name:  "empty input — нет строк, все поля = zero value",
			input: "",
			check: func(t *testing.T, p *HeapProfile) {
				if p.HeapAllocMB != 0 {
					t.Errorf("HeapAllocMB = %f, want 0", p.HeapAllocMB)
				}
			},
		},
		{
			name: "heap_alloc only — одно поле, 1048576 байт = 1 MiB",
			input: `heap_alloc: 1048576
`,
			check: func(t *testing.T, p *HeapProfile) {
				// 1048576 / 1024 / 1024 = 1.0 MB
				if p.HeapAllocMB != 1 {
					t.Errorf("HeapAllocMB = %f, want 1", p.HeapAllocMB)
				}
			},
		},
		{
			name: "multiple fields — все 18 полей заполнены",
			input: `heap_alloc: 1048576
heap_sys: 2097152
heap_idle: 524288
heap_inuse: 1048576
heap_released: 262144
heap_objects: 1000
total_alloc: 4194304
alloc: 1048576
free: 524288
stack_inuse: 262144
stack_sys: 524288
mspan_inuse: 131072
mcache_inuse: 65536
gc_sys: 131072
other_sys: 65536
next_gc: 2097152
pause_total: 1500000
num_gc: 10
`,
			check: func(t *testing.T, p *HeapProfile) {
				if p.HeapAllocMB != 1 {
					t.Errorf("HeapAllocMB = %f, want 1", p.HeapAllocMB)
				}
				if p.HeapSysMB != 2 {
					t.Errorf("HeapSysMB = %f, want 2", p.HeapSysMB)
				}
				if p.HeapObjects != 1000 {
					t.Errorf("HeapObjects = %d, want 1000", p.HeapObjects)
				}
				if p.NumGC != 10 {
					t.Errorf("NumGC = %d, want 10", p.NumGC)
				}
				// 1500000 нс / 1000000 = 1.5 мс
				if p.PauseTotalMS != 1.5 {
					t.Errorf("PauseTotalMS = %f, want 1.5", p.PauseTotalMS)
				}
			},
		},
		{
			name: "with comments — строки с # пропускаются",
			input: `# Heap profile
heap_alloc: 1048576
# Comment line
heap_sys: 2097152
`,
			check: func(t *testing.T, p *HeapProfile) {
				if p.HeapAllocMB != 1 {
					t.Errorf("HeapAllocMB = %f, want 1", p.HeapAllocMB)
				}
			},
		},
		{
			name: "with empty lines — пустые строки пропускаются",
			input: `
heap_alloc: 1048576

heap_sys: 2097152

`,
			check: func(t *testing.T, p *HeapProfile) {
				if p.HeapAllocMB != 1 {
					t.Errorf("HeapAllocMB = %f, want 1", p.HeapAllocMB)
				}
			},
		},
		{
			name: "unknown fields ignored — неизвестные ключи пропускаются без ошибки",
			input: `heap_alloc: 1048576
unknown_field: 12345
heap_sys: 2097152
`,
			check: func(t *testing.T, p *HeapProfile) {
				if p.HeapAllocMB != 1 {
					t.Errorf("HeapAllocMB = %f, want 1", p.HeapAllocMB)
				}
			},
		},
		{
			name: "num_gc overflow — значение > MaxUint32 игнорируется",
			input: `num_gc: 9999999999
`,
			check: func(t *testing.T, p *HeapProfile) {
				// 9999999999 > 4294967295 (MaxUint32) → NumGC остаётся 0
				if p.NumGC != 0 {
					t.Errorf("NumGC = %d, want 0 (overflow ignored)", p.NumGC)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := strings.NewReader(tt.input)
			profile, err := ParsePprofHeap(r)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParsePprofHeap() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.check != nil {
				tt.check(t, profile)
			}
		})
	}
}

// TestParsePprofHeapConversion проверяет конвертацию единиц измерения.
//
// Конвертация:
//   - Байты → MB: value / 1024 / 1024
//   - Наносекунды → ms: value / 1000000
//
// Примеры:
//   - heap_alloc: 1048576 → 1048576 / 1024 / 1024 = 1.0 MB
//   - pause_total: 1500000 → 1500000 / 1000000 = 1.5 ms
func TestParsePprofHeapConversion(t *testing.T) {
	input := `heap_alloc: 1048576
pause_total: 1000000
`

	r := strings.NewReader(input)
	profile, err := ParsePprofHeap(r)
	if err != nil {
		t.Fatalf("ParsePprofHeap() unexpected error: %v", err)
	}

	// 1048576 bytes / 1024 / 1024 = 1.0 MB
	expectedAlloc := 1048576.0 / 1024 / 1024
	if profile.HeapAllocMB != expectedAlloc {
		t.Errorf("HeapAllocMB = %f, want %f", profile.HeapAllocMB, expectedAlloc)
	}

	// 1000000 ns / 1000000 = 1.0 ms
	expectedPause := 1000000.0 / 1000000
	if profile.PauseTotalMS != expectedPause {
		t.Errorf("PauseTotalMS = %f, want %f", profile.PauseTotalMS, expectedPause)
	}
}

// TestHeapProfileZeroValue проверяет нулевое значение HeapProfile.
//
// Zero value HeapProfile{} имеет:
//   - Все float64 поля = 0
//   - HeapObjects = 0
//   - NumGC = 0
//
// Это безопасное значение — можно использовать без конструктора.
func TestHeapProfileZeroValue(t *testing.T) {
	profile := &HeapProfile{}
	if profile.HeapAllocMB != 0 {
		t.Errorf("zero HeapProfile.HeapAllocMB = %f, want 0", profile.HeapAllocMB)
	}
}

// TestParsePprofHeapNumGCMaxUint32 проверяет границу переполнения uint32.
//
// MaxUint32 = 4294967295. Значение 4294967296 = MaxUint32 + 1.
// Функция parseUint64 парсит как uint64, затем проверяет if v <= math.MaxUint32.
// Если значение > MaxUint32, NumGC остаётся 0 (не записывается).
func TestParsePprofHeapNumGCMaxUint32(t *testing.T) {
	input := `num_gc: 4294967296
`
	r := strings.NewReader(input)
	profile, err := ParsePprofHeap(r)
	if err != nil {
		t.Fatalf("ParsePprofHeap() unexpected error: %v", err)
	}

	// 4294967296 > MaxUint32 → NumGC = 0
	if profile.NumGC != 0 {
		t.Errorf("NumGC = %d, want 0 (overflow)", profile.NumGC)
	}
}

// TestParsePprofHeapNumGCMaxUint32Exact проверяет точное значение MaxUint32.
//
// MaxUint32 = 4294967295 — максимальное значение uint32.
// Значение должно быть успешно записано в NumGC.
func TestParsePprofHeapNumGCMaxUint32Exact(t *testing.T) {
	input := `num_gc: 4294967295
`
	r := strings.NewReader(input)
	profile, err := ParsePprofHeap(r)
	if err != nil {
		t.Fatalf("ParsePprofHeap() unexpected error: %v", err)
	}

	// 4294967295 == MaxUint32 → NumGC = 4294967295
	if profile.NumGC != 4294967295 {
		t.Errorf("NumGC = %d, want 4294967295", profile.NumGC)
	}
}

// BenchmarkParsePprofHeap измеряет производительность парсинга pprof heap профиля.
//
// Входные данные: 18 полей типичного pprof heap профиля.
// Бенчмарк создаёт strings.Reader на каждой итерации.
//
// Ожидаемый результат (Go 1.23, Intel i3-10100):
//   - ~2700 ns/op, ~4272 B/op, 3 allocs/op
//
// Аллокации (3):
//   - 1× make([]GCStats, 0, 64) → нет, это gctrace
//   - 1× scanner.Text() → копирование строки
//   - 2× strings.TrimSpace → аллокация строки
//
// Оптимизация: split строки один раз через strings.IndexByte(':'),
// вместо двойного strings.SplitN (было 57 allocs/op).
func BenchmarkParsePprofHeap(b *testing.B) {
	input := `heap_alloc: 1048576
heap_sys: 2097152
heap_idle: 524288
heap_inuse: 1048576
heap_released: 262144
heap_objects: 1000
total_alloc: 4194304
alloc: 1048576
free: 524288
stack_inuse: 262144
stack_sys: 524288
mspan_inuse: 131072
mcache_inuse: 65536
gc_sys: 131072
other_sys: 65536
next_gc: 2097152
pause_total: 1500000
num_gc: 10
`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := strings.NewReader(input)
		_, _ = ParsePprofHeap(r)
	}
}

// TestParseBytesToMB проверяет конвертацию строки с числом байт в MB.
//
// Вспомогательная функция parseBytesToMB используется в ParsePprofHeap
// после предварительного разбиения строки через strings.IndexByte(':').
//
// Тестируемые сценарии:
//   - Валидное значение: "1048576" → 1.0
//   - Нет двоеточия: обрабатывается вызывающим кодом (index < 0)
//   - Невалидное число: "abc" → 0
//   - Пустое значение: "" → 0
func TestParseBytesToMB(t *testing.T) {
	tests := []struct {
		name string
		line string
		want float64
	}{
		{name: "valid", line: "1048576", want: 1.0},
		{name: "invalid number", line: "abc", want: 0},
		{name: "empty value", line: "", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseBytesToMB(tt.line)
			if got != tt.want {
				t.Errorf("parseBytesToMB(%q) = %f, want %f", tt.line, got, tt.want)
			}
		})
	}
}

// TestParseNSToMS проверяет конвертацию строки с числом наносекунд в ms.
//
// Вспомогательная функция parseNSToMS используется для поля pause_total.
//
// Тестируемые сценарии:
//   - Валидное значение: "1500000" → 1.5
//   - Невалидное число: "abc" → 0
//   - Пустое значение: "" → 0
func TestParseNSToMS(t *testing.T) {
	tests := []struct {
		name string
		line string
		want float64
	}{
		{name: "valid", line: "1500000", want: 1.5},
		{name: "invalid number", line: "abc", want: 0},
		{name: "empty value", line: "", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseNSToMS(tt.line)
			if got != tt.want {
				t.Errorf("parseNSToMS(%q) = %f, want %f", tt.line, got, tt.want)
			}
		})
	}
}

// TestParseUint64 проверяет разбор строки как uint64.
//
// Вспомогательная функция parseUint64 используется для полей heap_objects и num_gc.
//
// Тестируемые сценарии:
//   - Валидное значение: "10" → 10
//   - Невалидное число: "abc" → 0
//   - Дробное значение: "3.14" → 0 (ParseUint не принимает точки)
//   - Пустое значение: "" → 0
func TestParseUint64(t *testing.T) {
	tests := []struct {
		name string
		line string
		want uint64
	}{
		{name: "valid", line: "10", want: 10},
		{name: "invalid number", line: "abc", want: 0},
		{name: "float value", line: "3.14", want: 0},
		{name: "empty value", line: "", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseUint64(tt.line)
			if got != tt.want {
				t.Errorf("parseUint64(%q) = %d, want %d", tt.line, got, tt.want)
			}
		})
	}
}

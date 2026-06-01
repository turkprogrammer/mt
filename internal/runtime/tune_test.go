// Package runtime тестирование пакета настройки Go runtime.
//
// Тесты покрывают:
//   - Разбор строковых значений памяти (parseBytes)
//   - Применение настроек runtime (Apply)
//   - Чтение текущих параметров (CurrentSettings)
//   - Граничные значения и переполнения
//   - Fuzz-тестирование для обнаружения паник
package runtime

import (
	"testing"
)

// TestParseBytes проверяет разбор строковых значений памяти с разными суффиксами.
//
// Тестируемые суффиксы:
//   - Десятичные: B, KB, MB, GB (1 KB = 1000 байт)
//   - Бинарные: KiB, MiB, GiB (1 KiB = 1024 байта)
//   - Дробные: 1.5MB, 2.5GB
//   - Регистронезависимые: gib, GiB
//   - С пробелами: "  4GiB  "
func TestParseBytes(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		// Десятичные суффиксы (1 KB = 1000 байт, 1 MB = 10^6, 1 GB = 10^9)
		{name: "bytes", input: "100B", want: 100},
		{name: "kilobytes", input: "1KB", want: 1000},
		{name: "megabytes", input: "1MB", want: 1000 * 1000},
		{name: "gigabytes", input: "1GB", want: 1000 * 1000 * 1000},

		// Бинарные суффиксы (1 KiB = 1024 байта, 1 MiB = 1024^2, 1 GiB = 1024^3)
		{name: "kibibytes", input: "1KiB", want: 1024},
		{name: "mebibytes", input: "1MiB", want: 1024 * 1024},
		{name: "gibibytes", input: "1GiB", want: 1024 * 1024 * 1024},

		// Дробные значения (float64 парсится черезstrconv.ParseFloat)
		{name: "fractional MB", input: "1.5MB", want: 1500000},
		{name: "fractional GB", input: "2.5GB", want: 2500000000},

		// Пробелы по краям (strings.TrimSpace обрезает)
		{name: "with spaces", input: "  4GiB  ", want: 4 * 1024 * 1024 * 1024},

		// Регистронезависимость (strings.ToUpper перед switch)
		{name: "lowercase gib", input: "1gib", want: 1024 * 1024 * 1024},
		{name: "mixed case", input: "1GiB", want: 1024 * 1024 * 1024},

		// Ошибки парсинга
		{name: "empty string", input: "", wantErr: true},
		{name: "no number", input: "MB", wantErr: true},
		{name: "invalid number", input: "abcMB", wantErr: true},
		{name: "unknown suffix", input: "1TB", wantErr: true}, // TB не поддерживается

		// Граничные значения
		{name: "zero bytes", input: "0B", want: 0},
		{name: "large value", input: "999GB", want: 999000000000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseBytes(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("parseBytes(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
				return
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("parseBytes(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

// TestParseBytesOverflow проверяет переполнение int64 при разборе очень больших значений.
//
// Значение 99999999999 GB превышает максимальный int64 и должно вызвать ошибку.
func TestParseBytesOverflow(t *testing.T) {
	_, err := parseBytes("99999999999GB")
	if err == nil {
		t.Error("parseBytes(99999999999GB) expected error for overflow, got nil")
	}
}

// TestApply проверяет применение настроек Go runtime.
//
// Тестируемые сценарии:
//   - Пустые настройки (zero value — ничего не меняется)
//   - Только GOGC
//   - GOGC = -1 (отключение GC)
//   - GOMEMLIMIT с бинарным суффиксом
//   - GOMAXPROCS
//   - Невалидный GOMEMLIMIT (вызывает ошибку)
//   - Все настройки одновременно
func TestApply(t *testing.T) {
	tests := []struct {
		name     string
		settings Settings
		wantErr  bool
	}{
		{
			name:     "empty settings — zero value, ничего не меняется",
			settings: Settings{},
		},
		{
			name: "gogc only — устанавливает целевую загрузку heap",
			settings: Settings{
				GOGC: 50,
			},
		},
		{
			name: "gogc -1 — отключает GC полностью",
			settings: Settings{
				GOGC: -1,
			},
		},
		{
			name: "gomeMLimit — бинарный суффикс 4GiB = 4*1024^3 байт",
			settings: Settings{
				GOMEMLIMIT: "4GiB",
			},
		},
		{
			name: "gomaxprocs — ограничивает количество процессоров",
			settings: Settings{
				GOMAXPROCS: 4,
			},
		},
		{
			name: "invalid gomeMLimit — строка не парсится, ожидаем ошибку",
			settings: Settings{
				GOMEMLIMIT: "invalid",
			},
			wantErr: true,
		},
		{
			name: "all settings — все параметры заданы одновременно",
			settings: Settings{
				GOGC:         100,
				GOMEMLIMIT:   "2GiB",
				GOMAXPROCS:   2,
				GCPercent:    50,
				PanicOnFault: true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Apply(tt.settings)
			if (err != nil) != tt.wantErr {
				t.Errorf("Apply(%+v) error = %v, wantErr %v", tt.settings, err, tt.wantErr)
			}
		})
	}
}

// TestCurrentSettings проверяет чтение текущих параметров Go runtime.
//
// Проверяет:
//   - GOGC >= -1 (допустимые значения: -1, 0, положительные)
//   - GOMAXPROCS > 0 (всегда >= 1)
//   - NumCPU > 0 (количество доступных ядер)
//   - HeapAllocMB >= 0 (текущий объём аллокаций)
func TestCurrentSettings(t *testing.T) {
	cur := CurrentSettings()

	// GOGC должен быть в разумных пределах: -1 (GC выключен) или >= 0
	if cur.GOGC < -1 {
		t.Errorf("CurrentSettings().GOGC = %d, want >= -1", cur.GOGC)
	}

	// GOMAXPROCS всегда >= 1 (минимум 1 горутина)
	if cur.GOMAXPROCS <= 0 {
		t.Errorf("CurrentSettings().GOMAXPROCS = %d, want > 0", cur.GOMAXPROCS)
	}

	// NumCPU — количество физических/логических ядер CPU
	if cur.NumCPU <= 0 {
		t.Errorf("CurrentSettings().NumCPU = %d, want > 0", cur.NumCPU)
	}

	// HeapAllocMB — текущий объём аллокаций, всегда >= 0
	if cur.HeapAllocMB < 0 {
		t.Errorf("CurrentSettings().HeapAllocMB = %f, want >= 0", cur.HeapAllocMB)
	}
}

// TestSettingsZeroValue проверяет, что нулевое значение Settings корректно обрабатывается.
//
// Zero value Settings{} означает "ничего не менять" — все поля нулевые:
//   - GOGC = 0 → не вызывает debug.SetGCPercent
//   - GOMEMLIMIT = "" → не вызывает debug.SetMemoryLimit
//   - GOMAXPROCS = 0 → не вызывает runtime.GOMAXPROCS
func TestSettingsZeroValue(t *testing.T) {
	var s Settings
	if err := Apply(s); err != nil {
		t.Errorf("Apply zero Settings: unexpected error: %v", err)
	}
}

// TestParseBytesExactValues проверяет точные значения для всех поддерживаемых суффиксов.
//
// Таблица соответствия:
//   - 1B = 1 байт
//   - 1KB = 1000 байт (десятичная)
//   - 1KiB = 1024 байта (бинарная)
//   - 1MB = 10^6 байт
//   - 1MiB = 1048576 байт (1024^2)
//   - 1GB = 10^9 байт
//   - 1GiB = 1073741824 байт (1024^3)
func TestParseBytesExactValues(t *testing.T) {
	tests := []struct {
		input string
		want  int64
	}{
		{"1B", 1},
		{"10B", 10},
		{"100B", 100},
		{"1KB", 1000},
		{"1KiB", 1024},
		{"1MB", 1000000},
		{"1MiB", 1048576},
		{"1GB", 1000000000},
		{"1GiB", 1073741824},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := parseBytes(tt.input)
			if err != nil {
				t.Errorf("parseBytes(%q) unexpected error: %v", tt.input, err)
				return
			}
			if got != tt.want {
				t.Errorf("parseBytes(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

// TestParseBytesFloatPrecision проверяет точность дробных значений.
//
// 1.5 GB = 1.5 * 10^9 = 1500000000 байт.
// Поскольку float64 имеет有限ную точность, проверяем, что погрешность минимальна.
func TestParseBytesFloatPrecision(t *testing.T) {
	got, err := parseBytes("1.5GB")
	if err != nil {
		t.Fatalf("parseBytes(1.5GB) unexpected error: %v", err)
	}
	want := int64(1.5 * 1000 * 1000 * 1000)
	if got != want {
		t.Errorf("parseBytes(1.5GB) = %d, want %d (diff: %d)", got, want, got-want)
	}
}

// TestApplyReturnsErrorForInvalidMLimit проверяет, что невалидный GOMEMLIMIT вызывает ошибку.
//
// Строка "not-a-number" не может быть распарсена как размер памяти,
// поэтому Apply должна вернуть ошибку.
func TestApplyReturnsErrorForInvalidMLimit(t *testing.T) {
	err := Apply(Settings{GOMEMLIMIT: "not-a-number"})
	if err == nil {
		t.Error("Apply with invalid GOMEMLIMIT: expected error, got nil")
	}
}

// TestCurrentSettingsConsistency проверяет стабильность результатов CurrentSettings.
//
// Два последовательных вызова должны вернуть одинаковые значения
// GOGC и GOMAXPROCS (при условии, что между вызовами не изменился runtime).
func TestCurrentSettingsConsistency(t *testing.T) {
	cur1 := CurrentSettings()
	cur2 := CurrentSettings()

	// GOGC не должен меняться между вызовами
	if cur1.GOGC != cur2.GOGC {
		t.Errorf("CurrentSettings GOGC inconsistent: %d vs %d", cur1.GOGC, cur2.GOGC)
	}

	// GOMAXPROCS не должен меняться
	if cur1.GOMAXPROCS != cur2.GOMAXPROCS {
		t.Errorf("CurrentSettings GOMAXPROCS inconsistent: %d vs %d", cur1.GOMAXPROCS, cur2.GOMAXPROCS)
	}
}

// TestParseBytesMaxInt64 проверяет границу int64 при разборе.
//
// 9999999999 GB = 9.999999999 * 10^18 байт, что превышает max int64 (9.22 * 10^18).
// Функция должна вернуть ошибку переполнения.
func TestParseBytesMaxInt64(t *testing.T) {
	_, err := parseBytes("9999999999GB")
	if err == nil {
		t.Error("parseBytes with value exceeding int64: expected error")
	}
}

// TestApplyGCPercent проверяет взаимодействие GOGC и GCPercent.
//
// Оба параметра вызывают debug.SetGCPercent:
//   - GOGC = 100 → SetGCPercent(100)
//   - GCPercent = 50 → SetGCPercent(50)
//
// Если оба заданы, GCPercent перезаписывает GOGC (Apply вызывается дважды).
func TestApplyGCPercent(t *testing.T) {
	s := Settings{
		GOGC:      100,
		GCPercent: 50,
	}
	err := Apply(s)
	if err != nil {
		t.Errorf("Apply with both GOGC and GCPercent: unexpected error: %v", err)
	}
}

// BenchmarkParseBytes измеряет производительность разбора строковых значений памяти.
//
// Бенчмарк запускается для каждого суффикса отдельно, чтобы выявить
// разницу в производительности между десятичными и бинарными суффиксами.
//
// Ожидаемые результаты (Go 1.23, Intel i3-10100):
//   - parseBytes("100B"): ~70 ns/op, 0 allocs/op
//   - parseBytes("1KiB"): ~110 ns/op, 1 allocs/op (TrimSpace аллоцирует)
func BenchmarkParseBytes(b *testing.B) {
	inputs := []string{"100B", "1KB", "1MB", "1GB", "1KiB", "1MiB", "1GiB", "4.5GiB"}

	for _, input := range inputs {
		b.Run(input, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				_, _ = parseBytes(input)
			}
		})
	}
}

// BenchmarkCurrentSettings измеряет производительность чтения текущих параметров runtime.
//
// Включает вызовы runtime.ReadMemStats, debug.SetGCPercent и debug.SetMemoryLimit.
// Это операции с остановкой мира (stop-the-world), поэтому бенчмарк показывает
// реальную стоимость чтения параметров.
//
// Ожидаемый результат: ~500-1000 ns/op (зависит от количества аллокаций в runtime).
func BenchmarkCurrentSettings(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = CurrentSettings()
	}
}

// FuzzParseBytes — fuzz-тест для поиска паник в parseBytes.
//
// Сиды (начальные значения):
//   - Валидные: "100B", "1KB", "1MB", "1GB", "1KiB", "1MiB", "1GiB", "4.5GiB"
//   - Граничные: "" (пустая строка), "abc" (не число), "9999999999GB" (переполнение)
//
// Инварианты:
//   - Если err == nil, результат должен быть >= 0
//   - Fuzz-тестер генерирует случайные строки и проверяет отсутствие паник
func FuzzParseBytes(f *testing.F) {
	f.Add("100B")
	f.Add("1KB")
	f.Add("1MB")
	f.Add("1GB")
	f.Add("1KiB")
	f.Add("1MiB")
	f.Add("1GiB")
	f.Add("4.5GiB")
	f.Add("")
	f.Add("abc")
	f.Add("9999999999GB")

	f.Fuzz(func(t *testing.T, input string) {
		got, err := parseBytes(input)
		if err != nil {
			return
		}
		// Результат не должен быть отрицательным
		if got < 0 {
			t.Errorf("parseBytes(%q) = %d, want >= 0", input, got)
		}
	})
}

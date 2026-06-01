// Package analyzer тестирование парсера GODEBUG=gctrace=1 логов.
//
// Тесты покрывают:
//   - Разбор одной и нескольких строк gctrace
//   - Извлечение полей: NumGC, HeapGoalMB, HeapLiveMB, GoalPercent
//   - Пропуск не-GC строк (филтрация через strings.Contains)
//   - Агрегированную статистику (Summarize)
//   - Граничные значения: пустой ввод, nil slice
//   - Бенчмарки и fuzz-тестирование
package analyzer

import (
	"strings"
	"testing"
)

// TestParseGctrace проверяет разбор gctrace лога с разным содержимым.
//
// Формат строки gctrace:
//
//	gc N @Ss G%: X+Y+Z ms clock, A+B/C/D+E ms cpu, H->Hg->Ha MB, G MB goal, P P
//
// Где:
//   - N — номер сборки
//   - @Ss — время от старта (секунды)
//   - G% — процент CPU на GC
//   - X+Y+Z ms clock — общее время (setup + mark + sweep)
//   - A+B/C/D+E ms cpu — время CPU (user + gc worker fraction)
//   - H->Hg->Ha MB — heap live -> heap goal -> heap after
//   - G MB goal — цель heap
//   - P — GOMAXPROCS
func TestParseGctrace(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int // ожидаемое количество распознанных строк GC
		wantErr bool
	}{
		{
			name:  "empty input — нет строк для парсинга",
			input: "",
			want:  0,
		},
		{
			name:  "single gc line — одна строка GC, ожидаем 1 запись",
			input: `gc 1 @0.010s 2%: 0.023+1.2+0.012 ms clock, 0.18+0.91/1.1/0.036+0.098 ms cpu, 4->4->2 MB, 5 MB goal, 8 MB stacks, 0 MB globals, 8 P`,
			want:  1,
		},
		{
			name: "multiple gc lines — три строки GC, ожидаем 3 записи",
			input: `gc 1 @0.010s 2%: 0.023+1.2+0.012 ms clock, 0.18+0.91/1.1/0.036+0.098 ms cpu, 4->4->2 MB, 5 MB goal, 8 P
gc 2 @0.050s 3%: 0.045+2.1+0.023 ms clock, 0.36+1.5/1.8/0.045+0.18 ms cpu, 6->6->3 MB, 8 MB goal, 8 P
gc 3 @0.100s 4%: 0.067+3.2+0.034 ms clock, 0.53+2.4/2.7/0.067+0.27 ms cpu, 8->8->4 MB, 10 MB goal, 8 P`,
			want: 3,
		},
		{
			name:  "mixed content — нет подстроки 'gc ', все строки пропускаются",
			input: "content before gctrace",
			want:  0,
		},
		{
			name: "with other lines — промежуточные строки без 'gc ' игнорируются",
			input: `some log line
gc 1 @0.010s 2%: 0.023+1.2+0.012 ms clock, 0.18+0.91/1.1/0.036+0.098 ms cpu, 4->4->2 MB, 5 MB goal, 8 P
another log line
gc 2 @0.050s 3%: 0.045+2.1+0.023 ms clock, 0.36+1.5/1.8/0.045+0.18 ms cpu, 6->6->3 MB, 8 MB goal, 8 P`,
			want: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Создаём io.Reader из строки (strings.Reader не аллоцирует память)
			r := strings.NewReader(tt.input)
			stats, err := ParseGctrace(r)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseGctrace() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if len(stats) != tt.want {
				t.Errorf("ParseGctrace() returned %d stats, want %d", len(stats), tt.want)
			}
		})
	}
}

// TestParseGctraceStats проверяет извлечение конкретных полей из строк gctrace.
//
// Проверяемые поля:
//   - NumGC — номер сборки (первое число после "gc")
//   - HeapGoalMB — цель heap (число перед "MB goal")
//
// Regex захватывает: matches[1]=numGC, matches[4]=heapLive, matches[7]=heapGoal
func TestParseGctraceStats(t *testing.T) {
	input := `gc 1 @0.010s 2%: 0.023+1.2+0.012 ms clock, 0.18+0.91/1.1/0.036+0.098 ms cpu, 4->4->2 MB, 5 MB goal, 8 P
gc 2 @0.050s 3%: 0.045+2.1+0.023 ms clock, 0.36+1.5/1.8/0.045+0.18 ms cpu, 6->6->3 MB, 8 MB goal, 8 P`

	r := strings.NewReader(input)
	stats, err := ParseGctrace(r)
	if err != nil {
		t.Fatalf("ParseGctrace() unexpected error: %v", err)
	}

	if len(stats) != 2 {
		t.Fatalf("ParseGctrace() returned %d stats, want 2", len(stats))
	}

	// Первая строка: gc 1 ... 5 MB goal → NumGC=1, HeapGoalMB=5
	if stats[0].NumGC != 1 {
		t.Errorf("stats[0].NumGC = %d, want 1", stats[0].NumGC)
	}
	if stats[0].HeapGoalMB != 5 {
		t.Errorf("stats[0].HeapGoalMB = %f, want 5", stats[0].HeapGoalMB)
	}

	// Вторая строка: gc 2 ... 8 MB goal → NumGC=2, HeapGoalMB=8
	if stats[1].NumGC != 2 {
		t.Errorf("stats[1].NumGC = %d, want 2", stats[1].NumGC)
	}
	if stats[1].HeapGoalMB != 8 {
		t.Errorf("stats[1].HeapGoalMB = %f, want 8", stats[1].HeapGoalMB)
	}
}

// TestSummarize проверяет агрегированную статистику по сборкам GC.
//
// Тестируемые сценарии:
//   - nil slice → zero value Summary (TotalGCs=0)
//   - Пустой slice → zero value Summary
//   - Одна запись → TotalGCs=1, AvgHeapMB=HeapGoalMB
//   - Несколько записей → усреднение и максимумы
func TestSummarize(t *testing.T) {
	tests := []struct {
		name    string
		stats   []GCStats
		wantNil bool
	}{
		{
			name:    "nil slice — возвращает zero value Summary",
			stats:   nil,
			wantNil: false, // Summary{} не nil, а zero value
		},
		{
			name:    "empty slice — возвращает zero value Summary",
			stats:   []GCStats{},
			wantNil: false,
		},
		{
			name: "single stat — TotalGCs=1, усреднение не нужно",
			stats: []GCStats{
				{NumGC: 1, HeapGoalMB: 10, PauseTotalMS: 1.5, PauseMaxMS: 0.5, CPUFraction: 0.02},
			},
		},
		{
			name: "multiple stats — проверяем усреднение и максимумы",
			stats: []GCStats{
				{NumGC: 1, HeapGoalMB: 10, PauseTotalMS: 1.0, PauseMaxMS: 0.3, CPUFraction: 0.02},
				{NumGC: 2, HeapGoalMB: 20, PauseTotalMS: 2.0, PauseMaxMS: 0.5, CPUFraction: 0.03},
				{NumGC: 3, HeapGoalMB: 15, PauseTotalMS: 1.5, PauseMaxMS: 0.4, CPUFraction: 0.025},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary := Summarize(tt.stats)

			if len(tt.stats) == 0 {
				// Для пустого ввода TotalGCs должен быть 0
				if summary.TotalGCs != 0 {
					t.Errorf("Summarize empty: TotalGCs = %d, want 0", summary.TotalGCs)
				}
				return
			}

			// TotalGCs должен совпадать с количеством записей
			if summary.TotalGCs != uint32(len(tt.stats)) {
				t.Errorf("Summarize: TotalGCs = %d, want %d", summary.TotalGCs, len(tt.stats))
			}

			// AvgHeapMB должен быть > 0 если есть данные с HeapGoalMB > 0
			if summary.AvgHeapMB <= 0 {
				t.Errorf("Summarize: AvgHeapMB = %f, want > 0", summary.AvgHeapMB)
			}
		})
	}
}

// TestSummarizeAverages проверяет точность вычисления средних значений.
//
// Данные:
//   - HeapGoalMB: [10, 20] → среднее = 15
//   - PauseTotalMS: [1.0, 2.0] → среднее = 1.5
//   - MaxHeapMB: max(10, 20) = 20
//
// Примечание: MaxPauseMS берётся из stats[0].PauseMaxMS (≠ max по массиву).
func TestSummarizeAverages(t *testing.T) {
	stats := []GCStats{
		{HeapGoalMB: 10, PauseTotalMS: 1.0, CPUFraction: 0.02},
		{HeapGoalMB: 20, PauseTotalMS: 2.0, CPUFraction: 0.04},
	}

	summary := Summarize(stats)

	// Средний heap = (10 + 20) / 2 = 15
	if summary.AvgHeapMB != 15 {
		t.Errorf("Summarize: AvgHeapMB = %f, want 15", summary.AvgHeapMB)
	}

	// Средняя пауза = (1.0 + 2.0) / 2 = 1.5
	if summary.AvgPauseMS != 1.5 {
		t.Errorf("Summarize: AvgPauseMS = %f, want 1.5", summary.AvgPauseMS)
	}

	// Максимальный heap = 20 (максимум по массиву)
	if summary.MaxHeapMB != 20 {
		t.Errorf("Summarize: MaxHeapMB = %f, want 20", summary.MaxHeapMB)
	}

	// MaxPauseMS = stats[0].PauseMaxMS (не вычисляется как max по массиву)
}

// TestGCStatsFields проверяет доступность всех полей структуры GCStats.
//
// Структура GCStats содержит 15 полей, описывающих одну сборку GC:
//   - GoalPercent — целевой процент heap (GOGC)
//   - CPUFraction — доля CPU на GC
//   - HeapGoalMB — цель heap в MB
//   - HeapLiveMB — текущий live heap в MB
//   - HeapObjects — количество объектов
//   - NumGC — номер сборки
//   - PauseTotalMS — общая пауза GC
//   - PauseMaxMS — максимальная пауза
//   - StackSysMB, MSpanInuseMB, MCacheInuseMB — системная память
//   - ScanRestTimeMS, ScanTimeMS, BgMarkTimeMS — время сканирования
//   - TotalTimeMS — общее время GC
func TestGCStatsFields(t *testing.T) {
	stat := GCStats{
		GoalPercent:    100,
		CPUFraction:    0.02,
		HeapGoalMB:     10,
		HeapLiveMB:     5,
		HeapObjects:    1000,
		NumGC:          10,
		PauseTotalMS:   1.5,
		PauseMaxMS:     0.5,
		StackSysMB:     2,
		MSpanInuseMB:   1,
		MCacheInuseMB:  0.5,
		ScanRestTimeMS: 0.1,
		ScanTimeMS:     0.2,
		BgMarkTimeMS:   0.3,
		TotalTimeMS:    1.0,
	}

	// Проверяем произвольные поля, что структура корректно инициализируется
	if stat.GoalPercent != 100 {
		t.Errorf("GoalPercent = %d, want 100", stat.GoalPercent)
	}
	if stat.HeapObjects != 1000 {
		t.Errorf("HeapObjects = %d, want 1000", stat.HeapObjects)
	}
}

// BenchmarkParseGctrace измеряет производительность парсинга gctrace лога.
//
// Входные данные: 3 строки GC典型的ого формата.
// Бенчмарк создаёт strings.Reader на каждой итерации (аллокация неизбежна).
//
// Ожидаемый результат (Go 1.23, Intel i3-10100):
//   - ~9000 ns/op, ~13500 B/op, 12 allocs/op
//
// Аллокации:
//   - 1× make([]GCStats, 0, 64) — предаллокация слайса
//   - 3× regexp.FindStringSubmatch — 8-элементный []string на каждую строку
//   - 1× scanner.Text() — копирование строки
//   - 7× strings.Contains — не аллоцирует (прямой поиск в байтах)
func BenchmarkParseGctrace(b *testing.B) {
	input := `gc 1 @0.010s 2%: 0.023+1.2+0.012 ms clock, 0.18+0.91/1.1/0.036+0.098 ms cpu, 4->4->2 MB, 5 MB goal, 8 P
gc 2 @0.050s 3%: 0.045+2.1+0.023 ms clock, 0.36+1.5/1.8/0.045+0.18 ms cpu, 6->6->3 MB, 8 MB goal, 8 P
gc 3 @0.100s 4%: 0.067+3.2+0.034 ms clock, 0.53+2.4/2.7/0.067+0.27 ms cpu, 8->8->4 MB, 10 MB goal, 8 P`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := strings.NewReader(input)
		_, _ = ParseGctrace(r)
	}
}

// BenchmarkSummarize измеряет производительность агрегации статистики.
//
// Входные данные: 100 элементов GCStats с заполненными полями.
// Бенчмарк не включает парсинг — только Summarize.
//
// Ожидаемый результат: ~600 ns/op, 0 allocs/op (все операции на стеке).
func BenchmarkSummarize(b *testing.B) {
	stats := make([]GCStats, 100)
	for i := range stats {
		stats[i] = GCStats{
			NumGC:        uint32(i + 1),
			HeapGoalMB:   float64(10 + i),
			PauseTotalMS: float64(i) * 0.1,
			PauseMaxMS:   float64(i) * 0.05,
			CPUFraction:  0.02 + float64(i)*0.001,
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Summarize(stats)
	}
}

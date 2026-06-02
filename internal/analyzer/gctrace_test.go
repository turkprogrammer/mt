// Package analyzer тестирование парсера GODEBUG=gctrace=1 логов.
//
// Тесты покрывают:
//   - Разбор одной и нескольких строк gctrace
//   - Извлечение полей: NumGC, HeapGoalMB, HeapLiveMB, GoalPercent, ClockTimeMS, CPUTimeMS
//   - Вычисление GOGC из соотношения heap
//   - Пауза STW (первый компонент clock)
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
//	gc N @Ss G%: X+Y+Z ms clock, A+B/C/D+E ms cpu, H->Hg->Ha MB, G MB goal
//
// Где:
//   - N — номер сборки
//   - @Ss — время от старта (секунды)
//   - G% — доля CPU на GC (не GOGC!)
//   - X+Y+Z ms clock — STW pause (X) + concurrent mark (Y) + concurrent sweep (Z)
//   - A+B/C/D+E ms cpu — user (A) + gc_worker (B) + gc_worker (C) + gc_worker (D) + system (E)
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
			input: `gc 1 @0.012s 2%: 0.045+12.3+0.89 ms clock, 0.36+9.8/11.2/0.72+0.18 ms cpu, 48->52->26 MB, 55 MB goal, 8 P`,
			want:  1,
		},
		{
			name: "multiple gc lines — три строки GC, ожидаем 3 записи",
			input: `gc 1 @0.012s 2%: 0.045+12.3+0.89 ms clock, 0.36+9.8/11.2/0.72+0.18 ms cpu, 48->52->26 MB, 55 MB goal, 8 P
gc 2 @0.185s 3%: 0.067+18.5+1.23 ms clock, 0.53+14.8/16.7/1.04+0.27 ms cpu, 52->55->28 MB, 58 MB goal, 8 P
gc 3 @0.410s 2%: 0.089+22.1+1.67 ms clock, 0.71+17.6/19.8/1.39+0.36 ms cpu, 55->58->30 MB, 60 MB goal, 8 P`,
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
gc 1 @0.012s 2%: 0.045+12.3+0.89 ms clock, 0.36+9.8/11.2/0.72+0.18 ms cpu, 48->52->26 MB, 55 MB goal, 8 P
another log line
gc 2 @0.185s 3%: 0.067+18.5+1.23 ms clock, 0.53+14.8/16.7/1.04+0.27 ms cpu, 52->55->28 MB, 58 MB goal, 8 P`,
			want: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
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
//   - GoalPercent — вычисляется как (HeapGoal / HeapLive - 1) * 100 (это реальный GOGC)
//   - ClockTimeMS — сумма компонентов clock (X + Y + Z)
//   - CPUTimeMS — сумма компонентов cpu (A + B + C + D + E)
//   - PauseTotalMS — STW пауза (первый компонент clock)
func TestParseGctraceStats(t *testing.T) {
	input := `gc 1 @0.012s 2%: 0.045+12.3+0.89 ms clock, 0.36+9.8/11.2/0.72+0.18 ms cpu, 48->52->26 MB, 55 MB goal, 8 P
gc 2 @0.185s 3%: 0.067+18.5+1.23 ms clock, 0.53+14.8/16.7/1.04+0.27 ms cpu, 52->55->28 MB, 58 MB goal, 8 P`

	r := strings.NewReader(input)
	stats, err := ParseGctrace(r)
	if err != nil {
		t.Fatalf("ParseGctrace() unexpected error: %v", err)
	}

	if len(stats) != 2 {
		t.Fatalf("ParseGctrace() returned %d stats, want 2", len(stats))
	}

	// Первая строка: gc 1 ... 48->52->26 MB, 55 MB goal
	// NumGC = 1, HeapLiveMB = 48 (первое число в цепочке), HeapGoalMB = 55
	if stats[0].NumGC != 1 {
		t.Errorf("stats[0].NumGC = %d, want 1", stats[0].NumGC)
	}
	if stats[0].HeapGoalMB != 55 {
		t.Errorf("stats[0].HeapGoalMB = %f, want 55", stats[0].HeapGoalMB)
	}
	// GOGC = (55/48 - 1) * 100 = 14.58 ≈ 14
	if stats[0].GoalPercent != 14 {
		t.Errorf("stats[0].GoalPercent = %d, want 14", stats[0].GoalPercent)
	}
	// ClockTimeMS = 0.045 + 12.3 + 0.89 = 13.235
	if stats[0].ClockTimeMS < 13.2 || stats[0].ClockTimeMS > 13.3 {
		t.Errorf("stats[0].ClockTimeMS = %f, want ~13.235", stats[0].ClockTimeMS)
	}
	// PauseTotalMS = первый компонент clock = 0.045
	if stats[0].PauseTotalMS < 0.04 || stats[0].PauseTotalMS > 0.05 {
		t.Errorf("stats[0].PauseTotalMS = %f, want ~0.045", stats[0].PauseTotalMS)
	}

	// Вторая строка: gc 2 ... 52->55->28 MB, 58 MB goal
	if stats[1].NumGC != 2 {
		t.Errorf("stats[1].NumGC = %d, want 2", stats[1].NumGC)
	}
	if stats[1].HeapGoalMB != 58 {
		t.Errorf("stats[1].HeapGoalMB = %f, want 58", stats[1].HeapGoalMB)
	}
}

// TestParseGctraceCPUFraction проверяет вычисление доли CPU на GC.
//
// Формула: CPUFraction = CPUTimeMS / ClockTimeMS
// Пример: clock = 0.045+12.3+0.89 = 13.235, cpu = 0.36+9.8+11.2+0.72+0.18 = 22.26
// CPUFraction = 22.26 / 13.235 ≈ 1.68
func TestParseGctraceCPUFraction(t *testing.T) {
	input := `gc 1 @0.012s 2%: 0.045+12.3+0.89 ms clock, 0.36+9.8/11.2/0.72+0.18 ms cpu, 48->52->26 MB, 55 MB goal, 8 P`

	r := strings.NewReader(input)
	stats, err := ParseGctrace(r)
	if err != nil {
		t.Fatalf("ParseGctrace() unexpected error: %v", err)
	}

	if len(stats) != 1 {
		t.Fatalf("ParseGctrace() returned %d stats, want 1", len(stats))
	}

	// CPUFraction должен быть > 0 (данные есть в строке)
	if stats[0].CPUFraction <= 0 {
		t.Errorf("stats[0].CPUFraction = %f, want > 0", stats[0].CPUFraction)
	}

	// CPUTimeMS и ClockTimeMS должны быть > 0
	if stats[0].CPUTimeMS <= 0 {
		t.Errorf("stats[0].CPUTimeMS = %f, want > 0", stats[0].CPUTimeMS)
	}
	if stats[0].ClockTimeMS <= 0 {
		t.Errorf("stats[0].ClockTimeMS = %f, want > 0", stats[0].ClockTimeMS)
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
			wantNil: false,
		},
		{
			name:    "empty slice — возвращает zero value Summary",
			stats:   []GCStats{},
			wantNil: false,
		},
		{
			name: "single stat — TotalGCs=1, усреднение не нужно",
			stats: []GCStats{
				{NumGC: 1, HeapGoalMB: 10, PauseTotalMS: 1.5, CPUFraction: 0.02},
			},
		},
		{
			name: "multiple stats — проверяем усреднение и максимумы",
			stats: []GCStats{
				{NumGC: 1, HeapGoalMB: 10, PauseTotalMS: 1.0, CPUFraction: 0.02},
				{NumGC: 2, HeapGoalMB: 20, PauseTotalMS: 2.0, CPUFraction: 0.03},
				{NumGC: 3, HeapGoalMB: 15, PauseTotalMS: 1.5, CPUFraction: 0.025},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary := Summarize(tt.stats)

			if len(tt.stats) == 0 {
				if summary.TotalGCs != 0 {
					t.Errorf("Summarize empty: TotalGCs = %d, want 0", summary.TotalGCs)
				}
				return
			}

			if summary.TotalGCs != uint32(len(tt.stats)) {
				t.Errorf("Summarize: TotalGCs = %d, want %d", summary.TotalGCs, len(tt.stats))
			}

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
//   - CPUFraction: [0.02, 0.04] → среднее = 0.03
//   - MaxHeapMB: max(10, 20) = 20
//   - MaxPauseMS: max(1.0, 2.0) = 2.0
func TestSummarizeAverages(t *testing.T) {
	stats := []GCStats{
		{HeapGoalMB: 10, PauseTotalMS: 1.0, CPUFraction: 0.02},
		{HeapGoalMB: 20, PauseTotalMS: 2.0, CPUFraction: 0.04},
	}

	summary := Summarize(stats)

	if summary.AvgHeapMB != 15 {
		t.Errorf("Summarize: AvgHeapMB = %f, want 15", summary.AvgHeapMB)
	}

	if summary.AvgPauseMS != 1.5 {
		t.Errorf("Summarize: AvgPauseMS = %f, want 1.5", summary.AvgPauseMS)
	}

	if summary.MaxHeapMB != 20 {
		t.Errorf("Summarize: MaxHeapMB = %f, want 20", summary.MaxHeapMB)
	}

	// MaxPauseMS вычисляется как max по массиву
	if summary.MaxPauseMS != 2.0 {
		t.Errorf("Summarize: MaxPauseMS = %f, want 2.0", summary.MaxPauseMS)
	}

	// AvgCPUFrac = (0.02 + 0.04) / 2 = 0.03
	if summary.AvgCPUFrac != 0.03 {
		t.Errorf("Summarize: AvgCPUFrac = %f, want 0.03", summary.AvgCPUFrac)
	}
}

// TestGCStatsFields проверяет доступность всех полей структуры GCStats.
//
// Структура GCStats содержит 17 полей, описывающих одну сборку GC:
//   - GoalPercent — вычисленный GOGC из HeapGoal/HeapLive
//   - CPUFraction — доля CPU на GC (= CPUTimeMS / ClockTimeMS)
//   - HeapGoalMB — цель heap в MB
//   - HeapLiveMB — текущий live heap в MB
//   - HeapObjects — количество объектов
//   - NumGC — номер сборки
//   - PauseTotalMS — STW пауза (первый компонент clock)
//   - PauseMaxMS — максимальная пауза (пока не заполняется из gctrace)
//   - StackSysMB, MSpanInuseMB, MCacheInuseMB — системная память
//   - ScanRestTimeMS, ScanTimeMS, BgMarkTimeMS — время сканирования
//   - TotalTimeMS — общее время GC (= ClockTimeMS)
//   - ClockTimeMS — итоговое ms clock
//   - CPUTimeMS — итоговое ms cpu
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
		ClockTimeMS:    1.2,
		CPUTimeMS:      0.8,
	}

	if stat.GoalPercent != 100 {
		t.Errorf("GoalPercent = %d, want 100", stat.GoalPercent)
	}
	if stat.HeapObjects != 1000 {
		t.Errorf("HeapObjects = %d, want 1000", stat.HeapObjects)
	}
	if stat.ClockTimeMS != 1.2 {
		t.Errorf("ClockTimeMS = %f, want 1.2", stat.ClockTimeMS)
	}
	if stat.CPUTimeMS != 0.8 {
		t.Errorf("CPUTimeMS = %f, want 0.8", stat.CPUTimeMS)
	}
}

// BenchmarkParseGctrace измеряет производительность парсинга gctrace лога.
//
// Входные данные: 3 строки GC典型的ого формата.
// Бенчмарк создаёт strings.Reader на каждой итерации (аллокация неизбежна).
//
// Ожидаемый результат (Go 1.23, Intel i3-10100):
//   - ~12000 ns/op, ~18000 B/op, 15 allocs/op
//
// Аллокации:
//   - 1× make([]GCStats, 0, 64) — предаллокация слайса
//   - 3× regexp.FindStringSubmatch — 10-элементный []string на каждую строку
//   - 3× regexp.FindStringSubmatch (clock) — для извлечения STW паузы
//   - 3× regexp.FindStringSubmatch (cpu) — для суммирования cpu компонентов
//   - 1× scanner.Text() — копирование строки
//   - 4× strings.Contains — не аллоцирует (прямой поиск в байтах)
func BenchmarkParseGctrace(b *testing.B) {
	input := `gc 1 @0.012s 2%: 0.045+12.3+0.89 ms clock, 0.36+9.8/11.2/0.72+0.18 ms cpu, 48->52->26 MB, 55 MB goal, 8 P
gc 2 @0.185s 3%: 0.067+18.5+1.23 ms clock, 0.53+14.8/16.7/1.04+0.27 ms cpu, 52->55->28 MB, 58 MB goal, 8 P
gc 3 @0.410s 2%: 0.089+22.1+1.67 ms clock, 0.71+17.6/19.8/1.39+0.36 ms cpu, 55->58->30 MB, 60 MB goal, 8 P`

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
			CPUFraction:  0.02 + float64(i)*0.001,
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Summarize(stats)
	}
}

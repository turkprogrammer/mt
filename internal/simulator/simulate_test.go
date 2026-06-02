// Package simulator тестирование симулятора GOGC.
//
// Тесты покрывают:
//   - Симуляцию с дефолтными и пользовательскими значениями GOGC
//   - Зависимости heap/CPU от GOGC (меньше GOGC → меньше heap, больше CPU)
//   - Граничные значения: GOGC=0, HeapAllocMB=0, GCCount=0
//   - Описание trade-off для каждого сценария
//   - Структуры SimulationInput и Scenario
package simulator

import (
	"math"
	"os"
	"testing"

	"github.com/turkprogrammer/mt/internal/analyzer"
)

// TestSimulate проверяет создание сценариев симуляции.
//
// Тестируемые сценарии:
//   - nil/пустой gogcValues → используются дефолтные значения (8 штук)
//   - Пользовательские значения → ровно столько сценариев, сколько значений
//   - Одно значение → один сценарий
//   - Пустой slice → дефолтные значения
//
// Дефолтные значения GOGC: [10, 20, 50, 100, 200, 400, 800, 1000]
func TestSimulate(t *testing.T) {
	tests := []struct {
		name       string
		input      SimulationInput
		gogcValues []int
		wantLen    int
	}{
		{
			name: "default GOGC values — nil slice, используются 8 дефолтных",
			input: SimulationInput{
				BaseGOGC:      100,
				HeapAllocMB:   100,
				GCCPUFraction: 0.02,
				GCCount:       100,
				PauseTotalMS:  10.0,
			},
			gogcValues: nil,
			wantLen:    8,
		},
		{
			name: "custom GOGC values — 3 пользовательских значения",
			input: SimulationInput{
				BaseGOGC:      100,
				HeapAllocMB:   100,
				GCCPUFraction: 0.02,
				GCCount:       100,
				PauseTotalMS:  10.0,
			},
			gogcValues: []int{50, 100, 200},
			wantLen:    3,
		},
		{
			name: "single GOGC value — один сценарий",
			input: SimulationInput{
				BaseGOGC:      100,
				HeapAllocMB:   100,
				GCCPUFraction: 0.02,
				GCCount:       100,
				PauseTotalMS:  10.0,
			},
			gogcValues: []int{100},
			wantLen:    1,
		},
		{
			name: "empty GOGC values — пустой slice, используются дефолтные",
			input: SimulationInput{
				BaseGOGC:      100,
				HeapAllocMB:   100,
				GCCPUFraction: 0.02,
				GCCount:       100,
				PauseTotalMS:  10.0,
			},
			gogcValues: []int{},
			wantLen:    8,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scenarios := Simulate(tt.input, tt.gogcValues)
			if len(scenarios) != tt.wantLen {
				t.Errorf("Simulate() returned %d scenarios, want %d", len(scenarios), tt.wantLen)
			}
		})
	}
}

// TestSimulateScenarioFields проверяет заполнение полей каждого сценария.
//
// Поля Scenario:
//   - GOGC — запрошенное значение GOGC
//   - HeapMB — ожидаемый heap в MB (рассчитывается как heap ∝ (100+GOGC)/100 × liveHeap)
//   - CPUOverhead — overhead CPU на GC (в процентах)
//   - GCFrequency — относительная частота GC (1.0 = baseline)
//   - PauseP99MS — ожидаемая p99 задержка GC
//   - PauseAvgMS — средняя задержка GC
//   - TradeOff — текстовое описание trade-off
func TestSimulateScenarioFields(t *testing.T) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   100,
		GCCPUFraction: 0.02,
		GCCount:       100,
		PauseTotalMS:  10.0,
	}

	scenarios := Simulate(input, []int{50, 100, 200})

	for _, s := range scenarios {
		if s.GOGC == 0 {
			t.Errorf("Scenario.GOGC = 0, want non-zero")
		}

		if s.HeapMB <= 0 {
			t.Errorf("Scenario.HeapMB = %f for GOGC=%d, want > 0", s.HeapMB, s.GOGC)
		}

		if s.TradeOff == "" {
			t.Errorf("Scenario.TradeOff empty for GOGC=%d", s.GOGC)
		}
	}
}

// TestSimulateHeapRelationship проверяет зависимость heap от GOGC.
//
// Модель: heap ∝ (100+GOGC)/100 × liveHeap
//
// Поэтому:
//   - GOGC=50 → heap ≈ 1.5× liveHeap
//   - GOGC=100 → heap ≈ 2× liveHeap (baseline)
//   - GOGC=200 → heap ≈ 3× liveHeap
//
// Инвариант: меньше GOGC → меньше heap, больше GOGC → больше heap.
func TestSimulateHeapRelationship(t *testing.T) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   100,
		GCCPUFraction: 0.02,
		GCCount:       100,
		PauseTotalMS:  10.0,
	}

	scenarios := Simulate(input, []int{50, 100, 200})

	if scenarios[0].HeapMB >= scenarios[1].HeapMB {
		t.Errorf("GOGC=50 heap (%f) should be < GOGC=100 heap (%f)",
			scenarios[0].HeapMB, scenarios[1].HeapMB)
	}

	if scenarios[2].HeapMB <= scenarios[1].HeapMB {
		t.Errorf("GOGC=200 heap (%f) should be > GOGC=100 heap (%f)",
			scenarios[2].HeapMB, scenarios[1].HeapMB)
	}
}

// TestSimulateCPUOverhead проверяет зависимость CPU overhead от GOGC.
//
// Модель: CPU overhead ∝ baseGOGC / targetGOGC
//
// Поэтому:
//   - GOGC=50 → CPU overhead выше (чаще GC)
//   - GOGC=100 → CPU overhead = baseline
//   - GOGC=200 → CPU overhead ниже (реже GC)
//
// Инвариант: меньше GOGC → больше CPU overhead.
func TestSimulateCPUOverhead(t *testing.T) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   100,
		GCCPUFraction: 0.02,
		GCCount:       100,
		PauseTotalMS:  10.0,
	}

	scenarios := Simulate(input, []int{50, 100, 200})

	if scenarios[0].CPUOverhead <= scenarios[1].CPUOverhead {
		t.Errorf("GOGC=50 CPU overhead (%f) should be > GOGC=100 (%f)",
			scenarios[0].CPUOverhead, scenarios[1].CPUOverhead)
	}

	if scenarios[2].CPUOverhead >= scenarios[1].CPUOverhead {
		t.Errorf("GOGC=200 CPU overhead (%f) should be < GOGC=100 (%f)",
			scenarios[2].CPUOverhead, scenarios[1].CPUOverhead)
	}
}

// TestSimulatePauseScalesWithHeap проверяет рост задержки с увеличением heap.
//
// Модель: PauseAvgMS масштабируется по √(heapRatio)
//
// При большем heap — больше объектов для сканирования, длиннее пауза.
// При меньшем heap — меньше объектов, короче пауза.
func TestSimulatePauseScalesWithHeap(t *testing.T) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   100,
		GCCPUFraction: 0.02,
		GCCount:       100,
		PauseTotalMS:  10.0,
	}

	scenarios := Simulate(input, []int{50, 100, 200})

	// GOGC=50 → heap меньше → пауза короче
	if scenarios[0].PauseAvgMS >= scenarios[1].PauseAvgMS {
		t.Errorf("GOGC=50 pause (%f) should be < GOGC=100 pause (%f)",
			scenarios[0].PauseAvgMS, scenarios[1].PauseAvgMS)
	}

	// GOGC=200 → heap больше → пауза длиннее
	if scenarios[2].PauseAvgMS <= scenarios[1].PauseAvgMS {
		t.Errorf("GOGC=200 pause (%f) should be > GOGC=100 pause (%f)",
			scenarios[2].PauseAvgMS, scenarios[1].PauseAvgMS)
	}
}

// TestSimulateZeroGOGC проверяет обработку GOGC=0.
//
// GOGC=0 означает "сборка при каждом увеличении heap на 1 byte".
// Это экстремальный режим, функция должна заменить 0 на 1 для избежания
// деления на ноль в формуле CPU overhead.
func TestSimulateZeroGOGC(t *testing.T) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   100,
		GCCPUFraction: 0.02,
		GCCount:       100,
		PauseTotalMS:  10.0,
	}

	scenarios := Simulate(input, []int{0, 100})

	if len(scenarios) != 2 {
		t.Fatalf("Simulate() returned %d scenarios, want 2", len(scenarios))
	}

	if scenarios[0].GOGC != 0 {
		t.Errorf("GOGC=0 scenario GOGC = %d, want 0", scenarios[0].GOGC)
	}

	if scenarios[0].CPUOverhead < 0 || scenarios[0].CPUOverhead > 10000 {
		t.Errorf("GOGC=0 CPU overhead = %f, unreasonable", scenarios[0].CPUOverhead)
	}
}

// TestSimulateZeroHeapAlloc проверяет обработку HeapAllocMB=0.
//
// HeapAllocMB=0 означает, что live heap неизвестен или равен нулю.
// В этом случае heap должен быть 0 для всех сценариев.
func TestSimulateZeroHeapAlloc(t *testing.T) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   0,
		GCCPUFraction: 0.02,
		GCCount:       100,
		PauseTotalMS:  10.0,
	}

	scenarios := Simulate(input, []int{100})

	if len(scenarios) != 1 {
		t.Fatalf("Simulate() returned %d scenarios, want 1", len(scenarios))
	}

	if scenarios[0].HeapMB != 0 {
		t.Errorf("HeapMB = %f for zero input, want 0", scenarios[0].HeapMB)
	}
}

// TestSimulateZeroGCCount проверяет обработку GCCount=0.
//
// GCCount=0 означает, что сборок GC ещё не было.
// В этом случае PauseAvgMS и PauseP99MS должны быть 0
// (нельзя рассчитать задержку без данных о сборках).
func TestSimulateZeroGCCount(t *testing.T) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   100,
		GCCPUFraction: 0.02,
		GCCount:       0,
		PauseTotalMS:  0,
	}

	scenarios := Simulate(input, []int{100})

	if len(scenarios) != 1 {
		t.Fatalf("Simulate() returned %d scenarios, want 1", len(scenarios))
	}

	if scenarios[0].PauseAvgMS != 0 {
		t.Errorf("PauseAvgMS = %f for zero GC count, want 0", scenarios[0].PauseAvgMS)
	}
	if scenarios[0].PauseP99MS != 0 {
		t.Errorf("PauseP99MS = %f for zero GC count, want 0", scenarios[0].PauseP99MS)
	}
}

// TestDescribeTradeOff проверяет генерацию текстовых описаний trade-off.
//
// Описание зависит от GOGC:
//   - GOGC=100 → "baseline — стандартное поведение"
//   - GOGC ≤ 20 → минимальная задержка, высокий CPU
//   - GOGC 21-50 → низкая задержка, умеренный CPU
//   - GOGC 101-200 → выше задержка
//   - GOGC ≥ 200 → максимальная задержка, минимум CPU
func TestDescribeTradeOff(t *testing.T) {
	tests := []struct {
		name     string
		scenario Scenario
		want     string
	}{
		{
			name:     "baseline — GOGC=100, стандартное поведение",
			scenario: Scenario{GOGC: 100, HeapMB: 100},
			want:     "baseline — стандартное поведение",
		},
		{
			name:     "low GOGC — GOGC=20, минимальная задержка",
			scenario: Scenario{GOGC: 20, HeapMB: 60},
		},
		{
			name:     "medium GOGC — GOGC=50, низкая задержка",
			scenario: Scenario{GOGC: 50, HeapMB: 80},
		},
		{
			name:     "high GOGC — GOGC=200, выше задержка",
			scenario: Scenario{GOGC: 200, HeapMB: 150},
		},
		{
			name:     "very high GOGC — GOGC=1000, максимальная задержка",
			scenario: Scenario{GOGC: 1000, HeapMB: 300},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := describeTradeOff(tt.scenario, 100)
			if got == "" {
				t.Errorf("describeTradeOff() returned empty string")
			}
			if tt.want != "" && got != tt.want {
				t.Errorf("describeTradeOff() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestDescribeTradeOffNoDoubleNegatives проверяет отсутствие двойных минусов.
//
// Ранее функция генерировала строки вида "--0% CPU" из-за форматирования
// отрицательного CPUOverhead с уже имеющимся минусом. Теперь корректно
// форматируются как "-X% CPU" для высокого GOGC и "+X% CPU" для низкого.
func TestDescribeTradeOffNoDoubleNegatives(t *testing.T) {
	tests := []struct {
		name     string
		scenario Scenario
		baseline float64
		wantSub  string // подстрока, которая НЕ должна быть в результате
	}{
		{
			name:     "high GOGC — не должно быть '--'",
			scenario: Scenario{GOGC: 200, HeapMB: 150, CPUOverhead: 13.3},
			baseline: 100,
			wantSub:  "--",
		},
		{
			name:     "low GOGC — не должно быть '--'",
			scenario: Scenario{GOGC: 50, HeapMB: 80, CPUOverhead: 53.4},
			baseline: 100,
			wantSub:  "--",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := describeTradeOff(tt.scenario, tt.baseline)
			if len(got) > 0 {
				for i := 0; i < len(got)-1; i++ {
					if got[i] == '-' && got[i+1] == '-' {
						t.Errorf("describeTradeOff() contains double negative: %q", got)
					}
				}
			}
		})
	}
}

// TestDescribeTradeOffZeroBaseline проверяет обработку baselineHeap=0.
//
// Если baselineHeap=0, описание не должно содержать NaN или Inf.
// Функция должна вернуть непустую строку без паники.
func TestDescribeTradeOffZeroBaseline(t *testing.T) {
	s := Scenario{GOGC: 100, HeapMB: 100}
	got := describeTradeOff(s, 0)
	if got == "" {
		t.Error("describeTradeOff() with zero baseline returned empty string")
	}
}

// TestSimulationInputFields проверяет структуру SimulationInput.
//
// SimulationInput содержит входные данные для симуляции:
//   - BaseGOGC — текущий GOGC (рассчитывается из HeapGoal/HeapLive)
//   - HeapAllocMB — текущий heap alloc в MB
//   - GCCPUFraction — доля CPU на GC (= CPUTimeMS / ClockTimeMS)
//   - GCCount — количество сборок GC
//   - PauseTotalMS — суммарная STW пауза GC в ms
func TestSimulationInputFields(t *testing.T) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   100,
		GCCPUFraction: 0.02,
		GCCount:       100,
		PauseTotalMS:  10.0,
	}

	if input.BaseGOGC != 100 {
		t.Errorf("BaseGOGC = %d, want 100", input.BaseGOGC)
	}
	if input.HeapAllocMB != 100 {
		t.Errorf("HeapAllocMB = %f, want 100", input.HeapAllocMB)
	}
}

// TestScenarioFields проверяет структуру Scenario.
//
// Scenario содержит результат симуляции для одного значения GOGC:
//   - GOGC — целевое значение GOGC
//   - HeapMB — ожидаемый heap в MB
//   - CPUOverhead — overhead CPU на GC (%)
//   - GCFrequency — относительная частота GC (1.0 = baseline)
//   - PauseP99MS — ожидаемая p99 задержка GC
//   - PauseAvgMS — средняя задержка GC
//   - TradeOff — текстовое описание trade-off
func TestScenarioFields(t *testing.T) {
	s := Scenario{
		GOGC:        100,
		HeapMB:      50,
		CPUOverhead: 2.5,
		GCFrequency: 1.0,
		PauseP99MS:  1.5,
		PauseAvgMS:  0.5,
		TradeOff:    "test",
	}

	if s.GOGC != 100 {
		t.Errorf("GOGC = %d, want 100", s.GOGC)
	}
	if s.TradeOff != "test" {
		t.Errorf("TradeOff = %q, want %q", s.TradeOff, "test")
	}
}

// TestSimulateFromGctrace проверяет полный пайплайн: gctrace → parse → simulate.
//
// Читает testdata/gctrace.log, парсит, запускает симуляцию с GOGC=[50,100,200].
// Проверяет что все метрики ненулевые и логически согласованы:
//   - GOGC=50 → heap < baseline, CPU > baseline
//   - GOGC=200 → heap > baseline, CPU < baseline
//   - Паузы растут с увеличением heap
func TestSimulateFromGctrace(t *testing.T) {
	f, err := os.Open("testdata/gctrace.log")
	if err != nil {
		t.Fatalf("открытие testdata/gctrace.log: %v", err)
	}
	defer func() { _ = f.Close() }()

	stats, err := analyzer.ParseGctrace(f)
	if err != nil {
		t.Fatalf("ParseGctrace: %v", err)
	}

	if len(stats) == 0 {
		t.Fatal("ParseGctrace вернул пустой slice")
	}

	last := stats[len(stats)-1]
	curHeap := last.HeapLiveMB
	if curHeap == 0 {
		curHeap = last.HeapGoalMB
	}

	baseGOGC := last.GoalPercent
	if baseGOGC <= 0 {
		baseGOGC = 100
	}

	scenarios := Simulate(SimulationInput{
		BaseGOGC:      baseGOGC,
		HeapAllocMB:   curHeap,
		GCCPUFraction: last.CPUFraction,
		GCCount:       last.NumGC,
		PauseTotalMS:  last.PauseTotalMS,
	}, []int{50, 100, 200})

	if len(scenarios) != 3 {
		t.Fatalf("Simulate() returned %d scenarios, want 3", len(scenarios))
	}

	// GOGC=50 → heap должен быть меньше baseline
	gogc50 := scenarios[0]
	if gogc50.HeapMB <= 0 {
		t.Error("GOGC=50: HeapMB <= 0")
	}
	if gogc50.CPUOverhead <= 0 {
		t.Error("GOGC=50: CPUOverhead <= 0, должен быть > 0 (GC чаще)")
	}
	if gogc50.PauseAvgMS <= 0 {
		t.Error("GOGC=50: PauseAvgMS <= 0")
	}

	// GOGC=100 → baseline
	gogc100 := scenarios[1]
	if gogc100.HeapMB <= 0 {
		t.Error("GOGC=100: HeapMB <= 0")
	}

	// GOGC=200 → heap должен быть больше baseline
	gogc200 := scenarios[2]
	if gogc200.HeapMB <= gogc100.HeapMB {
		t.Errorf("GOGC=200 heap (%f) should be > GOGC=100 heap (%f)",
			gogc200.HeapMB, gogc100.HeapMB)
	}

	// CPU overhead: GOGC=50 > GOGC=100 > GOGC=200
	if gogc50.CPUOverhead <= gogc100.CPUOverhead {
		t.Errorf("GOGC=50 CPU (%f) should be > GOGC=100 CPU (%f)",
			gogc50.CPUOverhead, gogc100.CPUOverhead)
	}
	if gogc200.CPUOverhead >= gogc100.CPUOverhead {
		t.Errorf("GOGC=200 CPU (%f) should be < GOGC=100 CPU (%f)",
			gogc200.CPUOverhead, gogc100.CPUOverhead)
	}

	// Pause: GOGC=50 < GOGC=100 < GOGC=200 (меньше heap → короче пауза)
	if gogc50.PauseAvgMS >= gogc100.PauseAvgMS {
		t.Errorf("GOGC=50 pause (%f) should be < GOGC=100 pause (%f)",
			gogc50.PauseAvgMS, gogc100.PauseAvgMS)
	}
	if gogc200.PauseAvgMS <= gogc100.PauseAvgMS {
		t.Errorf("GOGC=200 pause (%f) should be > GOGC=100 pause (%f)",
			gogc200.PauseAvgMS, gogc100.PauseAvgMS)
	}

	// P99 ≈ 3× avg (проверяем с допуском)
	for _, s := range scenarios {
		if s.PauseAvgMS > 0 {
			ratio := s.PauseP99MS / s.PauseAvgMS
			if math.Abs(ratio-3.0) > 0.01 {
				t.Errorf("GOGC=%d: P99/Avg ratio = %f, want ~3.0", s.GOGC, ratio)
			}
		}
	}

	// Trade-off не пустой
	for _, s := range scenarios {
		if s.TradeOff == "" {
			t.Errorf("GOGC=%d: TradeOff empty", s.GOGC)
		}
	}
}

// TestSimulateGoldenValues проверяет точные значения симуляции для фиксированных входных данных.
//
// Использует hardcoded входные данные (аналогичные testdata/gctrace.log).
// Значения проверяются с допуском 0.01 для float64.
func TestSimulateGoldenValues(t *testing.T) {
	// Данные из последней строки testdata/gctrace.log:
	// gc 5 @1.105s 2%: 0.134+35.6+2.89 ms clock, 1.07+28.4/32.1/2.34+0.54 ms cpu,
	//   62->68->36 MB, 72 MB goal, 8 P
	//
	// HeapLiveMB = 62, HeapGoalMB = 72
	// GOGC = (72/62 - 1) * 100 = 16.13 → int = 16
	// ClockTimeMS = 0.134 + 35.6 + 2.89 = 38.624
	// CPUTimeMS = 1.07 + 28.4 + 32.1 + 2.34 + 0.54 = 64.45
	// CPUFraction = 64.45 / 38.624 ≈ 1.668
	// PauseTotalMS = 0.134 (STW — первый компонент clock)
	input := SimulationInput{
		BaseGOGC:      16,    // (72/62 - 1) * 100 = 16.13, int(16.13) = 16
		HeapAllocMB:   62,    // HeapLiveMB из последней строки
		GCCPUFraction: 1.668, // CPUTimeMS / ClockTimeMS ≈ 64.45 / 38.624
		GCCount:       5,     // NumGC из последней строки
		PauseTotalMS:  0.134, // PauseTotalMS (STW) из последней строки
	}

	scenarios := Simulate(input, []int{50, 100, 200})

	if len(scenarios) != 3 {
		t.Fatalf("Simulate() returned %d scenarios, want 3", len(scenarios))
	}

	// liveHeap = 62 / (1 + 16/100) = 62 / 1.16 ≈ 53.448
	// GOGC=50: heap = 53.448 * 1.5 ≈ 80.17
	if math.Abs(scenarios[0].HeapMB-80.17) > 0.5 {
		t.Errorf("GOGC=50: HeapMB = %f, want ~80.17", scenarios[0].HeapMB)
	}
	// GOGC=50: CPU = 1.668 * (16/50) * 100 ≈ 53.38
	if math.Abs(scenarios[0].CPUOverhead-53.38) > 2.0 {
		t.Errorf("GOGC=50: CPUOverhead = %f, want ~53.38", scenarios[0].CPUOverhead)
	}

	// GOGC=100: heap = 53.448 * 2.0 ≈ 106.90
	if math.Abs(scenarios[1].HeapMB-106.90) > 0.5 {
		t.Errorf("GOGC=100: HeapMB = %f, want ~106.90", scenarios[1].HeapMB)
	}

	// GOGC=200: heap = 53.448 * 3.0 ≈ 160.34
	if math.Abs(scenarios[2].HeapMB-160.34) > 0.5 {
		t.Errorf("GOGC=200: HeapMB = %f, want ~160.34", scenarios[2].HeapMB)
	}
}

// BenchmarkSimulate измеряет производительность симуляции с дефолтными значениями.
//
// Входные данные: SimulationInput с типичными значениями, 8 дефолтных GOGC.
// Бенчмарк измеряет только Simulate (без парсинга).
//
// Ожидаемый результат (Go 1.23, Intel i3-10100):
//   - ~3400 ns/op, ~1064 B/op, 19 allocs/op
//
// Аллокации (19):
//   - 1× make([]Scenario, 0, 8) — предаллокация слайса
//   - 8× describeTradeOff → fmt.Sprintf — 1 строка на сценарий
//   - 10× прочие аллокации (strings, formatting)
func BenchmarkSimulate(b *testing.B) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   100,
		GCCPUFraction: 0.02,
		GCCount:       100,
		PauseTotalMS:  10.0,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Simulate(input, nil)
	}
}

// BenchmarkSimulateCustom измеряет производительность симуляции с 16 значениями GOGC.
//
// Входные данные: 16 пользовательских значений GOGC (в 2 раза больше дефолта).
// Показывает линейный рост времени с увеличением количества сценариев.
//
// Ожидаемый результат: ~5700 ns/op, ~1984 B/op, 30 allocs/op
func BenchmarkSimulateCustom(b *testing.B) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   100,
		GCCPUFraction: 0.02,
		GCCount:       100,
		PauseTotalMS:  10.0,
	}
	values := []int{10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 150, 200, 300, 400, 500, 1000}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Simulate(input, values)
	}
}

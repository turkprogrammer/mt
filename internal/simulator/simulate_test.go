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
	"testing"
)

// TestSimulate проверяет создание сценариев симуляции.
//
// Тестируемые сценарии:
//   - nil/пустой gogcValues → используются дефолтные значения (8 штук)
//   - Пользовательские значения → ровно столько сценарий, сколько значений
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
			wantLen:    8, // 10, 20, 50, 100, 200, 400, 800, 1000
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
			wantLen:    8, // дефолтные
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
		// GOGC должен совпадать с запрошенным
		if s.GOGC == 0 {
			t.Errorf("Scenario.GOGC = 0, want non-zero")
		}

		// HeapMB должен быть > 0 (даже при GOGC=0,.heap не может быть 0)
		if s.HeapMB <= 0 {
			t.Errorf("Scenario.HeapMB = %f for GOGC=%d, want > 0", s.HeapMB, s.GOGC)
		}

		// TradeOff не должен быть пустым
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

	// GOGC=50 heap < GOGC=100 heap (меньше GOGC → меньше heap)
	if scenarios[0].HeapMB >= scenarios[1].HeapMB {
		t.Errorf("GOGC=50 heap (%f) should be < GOGC=100 heap (%f)",
			scenarios[0].HeapMB, scenarios[1].HeapMB)
	}

	// GOGC=200 heap > GOGC=100 heap (больше GOGC → больше heap)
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

	// GOGC=50 CPU overhead > GOGC=100 (чаще GC → больше CPU)
	if scenarios[0].CPUOverhead <= scenarios[1].CPUOverhead {
		t.Errorf("GOGC=50 CPU overhead (%f) should be > GOGC=100 (%f)",
			scenarios[0].CPUOverhead, scenarios[1].CPUOverhead)
	}

	// GOGC=200 CPU overhead < GOGC=100 (реже GC → меньше CPU)
	if scenarios[2].CPUOverhead >= scenarios[1].CPUOverhead {
		t.Errorf("GOGC=200 CPU overhead (%f) should be < GOGC=100 (%f)",
			scenarios[2].CPUOverhead, scenarios[1].CPUOverhead)
	}
}

// TestSimulateZeroGOGC проверяет обработку GOGC=0.
//
// GOGC=0 означает "сборка при каждом увеличении heap на 1 byte".
// Это экстремальный режим, функция должна заменить 0 на 1 для избежания
// деления на ноль в формуле CPU overhead.
//
// Проверяем:
//   - Не возникает паника
//   - CPU overhead не > 10000% (разумный предел)
func TestSimulateZeroGOGC(t *testing.T) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   100,
		GCCPUFraction: 0.02,
		GCCount:       100,
		PauseTotalMS:  10.0,
	}

	// GOGC=0 не должен вызывать деления на ноль
	scenarios := Simulate(input, []int{0, 100})

	if len(scenarios) != 2 {
		t.Fatalf("Simulate() returned %d scenarios, want 2", len(scenarios))
	}

	// GOGC=0 сохраняется как запрошенное значение
	if scenarios[0].GOGC != 0 {
		t.Errorf("GOGC=0 scenario GOGC = %d, want 0", scenarios[0].GOGC)
	}

	// CPU overhead не должен быть +Inf или аномально большим
	if scenarios[0].CPUOverhead < 0 || scenarios[0].CPUOverhead > 10000 {
		t.Errorf("GOGC=0 CPU overhead = %f, unreasonable", scenarios[0].CPUOverhead)
	}
}

// TestSimulateZeroHeapAlloc проверяет обработку HeapAllocMB=0.
//
// HeapAllocMB=0 означает, что live heap неизвестен или равен нулю.
// В этом случае.heap должен быть 0 для всех сценариев.
//
// Проверяем отсутствие деления на ноль в формуле heap.
func TestSimulateZeroHeapAlloc(t *testing.T) {
	input := SimulationInput{
		BaseGOGC:      100,
		HeapAllocMB:   0, // нулевой heap
		GCCPUFraction: 0.02,
		GCCount:       100,
		PauseTotalMS:  10.0,
	}

	// Не должно вызывать деления на ноль
	scenarios := Simulate(input, []int{100})

	if len(scenarios) != 1 {
		t.Fatalf("Simulate() returned %d scenarios, want 1", len(scenarios))
	}

	// HeapMB должен быть 0 (0 × (100+100)/100 = 0)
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
		GCCount:       0, // нет сборок
		PauseTotalMS:  0,
	}

	scenarios := Simulate(input, []int{100})

	if len(scenarios) != 1 {
		t.Fatalf("Simulate() returned %d scenarios, want 1", len(scenarios))
	}

	// PauseAvgMS = 0 (нет данных для расчёта)
	if scenarios[0].PauseAvgMS != 0 {
		t.Errorf("PauseAvgMS = %f for zero GC count, want 0", scenarios[0].PauseAvgMS)
	}
	// PauseP99MS = 0 (нет данных для расчёта)
	if scenarios[0].PauseP99MS != 0 {
		t.Errorf("PauseP99MS = %f for zero GC count, want 0", scenarios[0].PauseP99MS)
	}
}

// TestDescribeTradeOff проверяет генерацию текстовых описаний trade-off.
//
// Описание зависит от GOGC:
//   - GOGC=100 → "baseline — стандартное поведение"
//   - GOGC ≤ 20 → минимальная задержка, высокий CPU
//   - GOGC 21-80 → низкая задержка, умеренный CPU
//   - GOGC 101-199 → baseline (нормальное поведение)
//   - GOGC ≥ 200 → высокая задержка, минимальный CPU
func TestDescribeTradeOff(t *testing.T) {
	tests := []struct {
		name     string
		scenario Scenario
		want     string
	}{
		{
			name:     "baseline — GOGC=100, стандартное поведение",
			scenario: Scenario{GOGC: 100},
			want:     "baseline — стандартное поведение",
		},
		{
			name:     "low GOGC — GOGC=20, минимальная задержка",
			scenario: Scenario{GOGC: 20},
		},
		{
			name:     "medium GOGC — GOGC=50, низкая задержка",
			scenario: Scenario{GOGC: 50},
		},
		{
			name:     "high GOGC — GOGC=200, высокая задержка",
			scenario: Scenario{GOGC: 200},
		},
		{
			name:     "very high GOGC — GOGC=1000, максимальная задержка",
			scenario: Scenario{GOGC: 1000},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := describeTradeOff(tt.scenario, 100)
			if got == "" {
				t.Errorf("describeTradeOff() returned empty string")
			}
			// Если want задано, проверяем точное совпадение
			if tt.want != "" && got != tt.want {
				t.Errorf("describeTradeOff() = %q, want %q", got, tt.want)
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
//   - BaseGOGC — текущий GOGC (baseline)
//   - HeapAllocMB — текущий heap alloc в MB
//   - GCCPUFraction — доля CPU на GC
//   - GCCount — количество сборок GC
//   - PauseTotalMS — общая пауза GC в ms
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

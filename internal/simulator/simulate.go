// Package simulator реализует движок симуляции GOGC.
// Моделирует влияние разных значений GOGC на heap, CPU и задержку GC.
package simulator

import (
	"fmt"
	"math"
)

// Scenario содержит результат симуляции для одного значения GOGC.
type Scenario struct {
	GOGC        int     `json:"gogc"`
	HeapMB      float64 `json:"heap_mb"`
	CPUOverhead float64 `json:"cpu_overhead"`
	GCFrequency float64 `json:"gc_frequency"`
	PauseP99MS  float64 `json:"pause_p99_ms"`
	PauseAvgMS  float64 `json:"pause_avg_ms"`
	TradeOff    string  `json:"trade_off"`
}

// defaultGOGCValues — значения GOGC по умолчанию для симуляции.
var defaultGOGCValues = []int{10, 20, 50, 100, 200, 400, 800, 1000}

// Simulate моделирует влияние разных значений GOGC на heap, CPU и задержку GC.
// Принимает входные данные (текущий GOGC, heap, CPU fraction) и массив целевых GOGC.
// Если gogcValues пуст, используются значения по умолчанию: 10, 20, 50, 100, 200, 400, 800, 1000.
func Simulate(in SimulationInput, gogcValues []int) []Scenario {
	if len(gogcValues) == 0 {
		gogcValues = defaultGOGCValues
	}

	scenarios := make([]Scenario, 0, len(gogcValues))

	for _, gogc := range gogcValues {
		s := simulateOne(in.BaseGOGC, gogc, in)
		scenarios = append(scenarios, s)
	}

	return scenarios
}

// SimulationInput содержит входные данные для симуляции GOGC.
type SimulationInput struct {
	BaseGOGC      int     // текущий GOGC (рассчитывается из HeapGoal/HeapLive)
	HeapAllocMB   float64 // текущий heap alloc в MB
	GCCPUFraction float64 // доля CPU на GC (из CPUTimeMS / ClockTimeMS)
	GCCount       uint32  // количество сборок
	PauseTotalMS  float64 // общая пауза STW GC в ms
}

// simulateOne — симуляция для одного значения GOGC.
func simulateOne(baseGOGC, targetGOGC int, in SimulationInput) Scenario {
	s := Scenario{
		GOGC: targetGOGC,
	}

	if baseGOGC <= 0 {
		baseGOGC = 100 // дефолт
	}

	// Защита от деления на ноль
	if targetGOGC <= 0 {
		targetGOGC = 1
	}

	// Модель heap:
	// heap ∝ (100 + GOGC) / 100 * liveHeap
	// При GOGC=100: heap = 2x live
	// При GOGC=50:  heap = 1.5x live
	// При GOGC=200: heap = 3x live
	liveHeap := in.HeapAllocMB / (1.0 + float64(baseGOGC)/100.0)
	s.HeapMB = liveHeap * (1.0 + float64(targetGOGC)/100.0)

	// Модель CPU overhead:
	// Чем ниже GOGC, тем чаще GC, больше CPU на сборку.
	// Относительная частота GC = baseGOGC / targetGOGC.
	// CPU overhead = baseline_cpu_fraction × relative_frequency × 100 (%).
	s.CPUOverhead = in.GCCPUFraction * (float64(baseGOGC) / float64(targetGOGC)) * 100

	// Модель частоты GC:
	// Чем выше GOGC, тем реже GC (относительно baseline).
	s.GCFrequency = float64(baseGOGC) / float64(targetGOGC)

	// Модель задержки (pause):
	// При меньшем GOGC — heap меньше, сканирование быстрее, пауза короче.
	// При большем GOGC — heap больше, сканирование дольше, пауза длиннее.
	// Масштабируем по корню из соотношения heap (линейная зависимость от количества объектов).
	if in.GCCount > 0 && in.HeapAllocMB > 0 {
		avgPauseMS := in.PauseTotalMS / float64(in.GCCount)
		heapRatio := max(s.HeapMB/in.HeapAllocMB, 0.1)
		s.PauseAvgMS = avgPauseMS * math.Sqrt(heapRatio)
		// P99: используем эвристику ~3× средняя (типичное распределение пауз Go GC)
		s.PauseP99MS = s.PauseAvgMS * 3.0
	}

	// Описание trade-off
	s.TradeOff = describeTradeOff(s, in.HeapAllocMB)

	return s
}

// describeTradeOff — описание trade-off для сценария.
func describeTradeOff(s Scenario, baselineHeap float64) string {
	var heapChange float64
	if baselineHeap > 0 {
		heapChange = ((s.HeapMB - baselineHeap) / baselineHeap) * 100
	}

	switch {
	case s.GOGC <= 20:
		if heapChange < 0 {
			return fmt.Sprintf("%.0f%% heap, +%.0f%% CPU, минимальная задержка", heapChange, s.CPUOverhead)
		}
		return fmt.Sprintf("+%.0f%% heap, +%.0f%% CPU, минимальная задержка", heapChange, s.CPUOverhead)
	case s.GOGC <= 50:
		if heapChange < 0 {
			return fmt.Sprintf("%.0f%% heap, +%.0f%% CPU, низкая задержка", heapChange, s.CPUOverhead)
		}
		return fmt.Sprintf("+%.0f%% heap, +%.0f%% CPU, низкая задержка", heapChange, s.CPUOverhead)
	case s.GOGC <= 100:
		return "baseline — стандартное поведение"
	case s.GOGC <= 200:
		return fmt.Sprintf("+%.0f%% heap, -%.0f%% CPU, выше задержка", heapChange, s.CPUOverhead)
	default:
		return fmt.Sprintf("+%.0f%% heap, минимум CPU, максимальная задержка", heapChange)
	}
}

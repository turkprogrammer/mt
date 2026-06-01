// Package analyzer парсит логи GODEBUG=gctrace=1 и pprof heap профили.
// Предоставляет функции для извлечения статистики сборки мусора и памяти.
package analyzer

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// GCStats содержит статистику сборки мусора, извлечённую из gctrace лога.
type GCStats struct {
	GoalPercent    int     // целевой процент heap
	CPUFraction    float64 // доля CPU на GC
	HeapGoalMB     float64 // цель heap в MB
	HeapLiveMB     float64 // текущий_live heap в MB
	HeapObjects    uint64  // количество объектов
	NumGC          uint32  // количество сборок
	PauseTotalMS   float64 // общая пауза GC в ms
	PauseMaxMS     float64 // максимальная пауза в ms
	StackSysMB     float64 // память стека в MB
	MSpanInuseMB   float64 // используется mspan в MB
	MCacheInuseMB  float64 // используется mcache в MB
	ScanRestTimeMS float64 // время сканирования в ms
	ScanTimeMS     float64 // время сканирования heap в ms
	BgMarkTimeMS   float64 // время фонового пометки в ms
	TotalTimeMS    float64 // общее время GC в ms
}

// Regex паттерны для разбора gctrace строк
var (
	// gc N @Ss G%: X+Y+Z ms clock, A+B/C/D+E ms cpu, H->Hg->Ha MB, G MB goal
	gcLineRe = regexp.MustCompile(`gc\s+(\d+)\s+@\s*([\d.]+)s\s+(\d+)%:\s+[\d.]+\+[\d.]+\+[\d.]+\s+ms\s+clock,\s+[\d.]+\+[\d.]+/[\d.]+/[\d.]+\+[\d.]+\s+ms\s+cpu,\s+(\d+)->(\d+)->(\d+)\s+MB,\s+(\d+)\s+MB goal`)
)

// ParseGctrace разбирает лог GODEBUG=gctrace=1 и возвращает статистику по каждой сборке.
// Поддерживает формат: gc N @Ss G%: X+Y+Z ms clock, A+B/C/D+E ms cpu, H->Hg->Ha MB, G MB goal.
// Нераспознанные строки пропускаются без ошибки.
func ParseGctrace(r io.Reader) ([]GCStats, error) {
	stats := make([]GCStats, 0, 64) // предаллокация: типичный gctrace 10-100 записей
	scanner := bufio.NewScanner(r)

	for scanner.Scan() {
		line := scanner.Text()

		if !strings.Contains(line, "gc ") {
			continue
		}

		stat, ok := parseLine(line)
		if !ok {
			continue // пропускаем не парсящиеся строки
		}

		stats = append(stats, stat)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("чтение gctrace: %w", err)
	}

	return stats, nil
}

// parseLine — разбор одной строки gctrace.
// Возвращает (статистика, true) при успехе или (нулевое значение, false) при неудаче.
func parseLine(line string) (GCStats, bool) {
	var stat GCStats

	// Основная строка gc N @Ss G%: X+Y+Z ms clock, A+B/C/D+E ms cpu, H->Hg->Ha MB, G MB goal
	// matches: [0]=full, [1]=numGC, [2]=time, [3]=cpuPercent, [4]=heapLive, [5]=heapGoal, [6]=heapAfter, [7]=targetGoal
	if matches := gcLineRe.FindStringSubmatch(line); len(matches) > 0 {
		stat.GoalPercent, _ = strconv.Atoi(matches[3])
		stat.HeapLiveMB, _ = strconv.ParseFloat(matches[4], 64)
		stat.HeapGoalMB, _ = strconv.ParseFloat(matches[7], 64)
		if v, err := strconv.ParseUint(matches[1], 10, 32); err == nil {
			stat.NumGC = uint32(v)
		}
		return stat, true
	}

	return GCStats{}, false
}

// Summary содержит агрегированную статистику по всем сборкам GC.
type Summary struct {
	TotalGCs    uint32  `json:"total_gcs"`
	TotalTimeMS float64 `json:"total_time_ms"`
	AvgPauseMS  float64 `json:"avg_pause_ms"`
	MaxPauseMS  float64 `json:"max_pause_ms"`
	AvgHeapMB   float64 `json:"avg_heap_mb"`
	MaxHeapMB   float64 `json:"max_heap_mb"`
	AvgCPUFrac  float64 `json:"avg_cpu_frac"`
}

// Summarize создаёт агрегированную сводку из массива статистик сборки.
// Вычисляет среднее и максимальное значения для пауз, heap и CPU.
func Summarize(stats []GCStats) Summary {
	if len(stats) == 0 {
		return Summary{}
	}

	s := Summary{
		TotalGCs:   uint32(len(stats)),
		MaxPauseMS: stats[0].PauseMaxMS,
		MaxHeapMB:  stats[0].HeapGoalMB,
	}

	var totalPause, totalHeap, totalCPU float64
	for _, st := range stats {
		totalPause += st.PauseTotalMS
		totalHeap += st.HeapGoalMB
		if st.CPUFraction > 0 {
			totalCPU += st.CPUFraction
		}
		if st.PauseMaxMS > s.MaxPauseMS {
			s.MaxPauseMS = st.PauseMaxMS
		}
		if st.HeapGoalMB > s.MaxHeapMB {
			s.MaxHeapMB = st.HeapGoalMB
		}
	}

	s.TotalTimeMS = totalPause
	s.AvgPauseMS = totalPause / float64(len(stats))
	s.AvgHeapMB = totalHeap / float64(len(stats))
	s.AvgCPUFrac = totalCPU / float64(len(stats))

	return s
}

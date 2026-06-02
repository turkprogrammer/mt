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
	GoalPercent    int     // доля CPU на GC из gctrace (не GOGC!)
	CPUFraction    float64 // доля CPU на GC (вычисляется из CPUTimeMS / ClockTimeMS)
	HeapGoalMB     float64 // цель heap в MB (число перед "MB goal")
	HeapLiveMB     float64 // текущий live heap в MB (среднее в цепочке H->Hg->Ha)
	HeapObjects    uint64  // количество объектов
	NumGC          uint32  // номер сборки
	PauseTotalMS   float64 // суммарная пауза STW (ms clock - ms cpu) в ms
	PauseMaxMS     float64 // максимальная STW пауза в ms (пока неизвестна из gctrace)
	StackSysMB     float64 // память стека в MB
	MSpanInuseMB   float64 // используется mspan в MB
	MCacheInuseMB  float64 // используется mcache в MB
	ScanRestTimeMS float64 // время сканирования в ms
	ScanTimeMS     float64 // время сканирования heap в ms
	BgMarkTimeMS   float64 // время фонового пометки в ms
	TotalTimeMS    float64 // общее время GC в ms (= ClockTimeMS)
	ClockTimeMS    float64 // итоговое ms clock (setup + mark + sweep)
	CPUTimeMS      float64 // итоговое ms cpu (user + gc worker + system)
}

// Regex паттерны для разбора gctrace строк.
// Формат: gc N @Ss G%: X+Y+Z ms clock, A+B/C/D+E ms cpu, H->Hg->Ha MB, G MB goal
var (
	// Основной regex для извлечения всех компонентов строки.
	// Группы захвата: [1]=numGC, [2]=time, [3]=cpuPercent, [4]=clock, [5]=cpu,
	// [6]=heapLive, [7]=heapAfter, [8]=heapGoal, [9]=targetGoal
	gcLineRe = regexp.MustCompile(
		`gc\s+(\d+)\s+@\s*([\d.]+)s\s+(\d+)%:\s+` +
			`([\d.]+\+[\d.]+\+[\d.]+)\s+ms\s+clock,\s+` +
			`([\d.]+\+[\d.]+/[\d.]+/[\d.]+\+[\d.]+)\s+ms\s+cpu,\s+` +
			`(\d+)->(\d+)->(\d+)\s+MB,\s+(\d+)\s+MB goal`,
	)

	// Regex для извлечения итогового значения ms cpu из подстроки "A+B/C/D+E ms cpu".
	// Вычисляется как сумма всех компонентов: A + B + C + D + E.
	cpuComponentsRe = regexp.MustCompile(`([\d.]+)\+([\d.]+)/([\d.]+)/([\d.]+)\+([\d.]+)`)

	// Regex для извлечения итогового значения ms clock из подстроки "X+Y+Z ms clock".
	// Вычисляется как сумма: X + Y + Z.
	clockComponentsRe = regexp.MustCompile(`([\d.]+)\+([\d.]+)\+([\d.]+)`)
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

	matches := gcLineRe.FindStringSubmatch(line)
	if len(matches) == 0 {
		return GCStats{}, false
	}

	// [1] = numGC
	if v, err := strconv.ParseUint(matches[1], 10, 32); err == nil {
		stat.NumGC = uint32(v)
	}

	// [3] = cpuPercent из "G%" — это доля CPU на GC, а НЕ GOGC
	stat.GoalPercent, _ = strconv.Atoi(matches[3])

	// [4] = clock строка "X+Y+Z" → сумма
	stat.ClockTimeMS = sumThreeComponents(matches[4])
	stat.TotalTimeMS = stat.ClockTimeMS

	// [5] = cpu строка "A+B/C/D+E" → сумма пяти компонентов
	stat.CPUTimeMS = sumFiveComponents(matches[5])

	// Доля CPU на GC = cpu_time / clock_time
	if stat.ClockTimeMS > 0 {
		stat.CPUFraction = stat.CPUTimeMS / stat.ClockTimeMS
	}

	// [6] = heapLive (среднее значение в цепочке H->Hg->Ha)
	stat.HeapLiveMB, _ = strconv.ParseFloat(matches[6], 64)

	// [9] = targetGoal — число перед "MB goal"
	stat.HeapGoalMB, _ = strconv.ParseFloat(matches[9], 64)

	// Вычисляем GOGC из соотношения heap: GOGC = (HeapGoal / HeapLive - 1) * 100
	if stat.HeapLiveMB > 0 {
		stat.GoalPercent = int((stat.HeapGoalMB/stat.HeapLiveMB - 1) * 100)
	}

	// STW пауза — первый компонент clock (формат: "X+Y+Z ms clock", где X = STW pause)
	clockMatches := clockComponentsRe.FindStringSubmatch(matches[4])
	if len(clockMatches) >= 2 {
		stat.PauseTotalMS, _ = strconv.ParseFloat(clockMatches[1], 64)
	}

	return stat, true
}

// sumThreeComponents суммирует три числа из строки "X+Y+Z".
func sumThreeComponents(s string) float64 {
	matches := clockComponentsRe.FindStringSubmatch(s)
	if len(matches) < 4 {
		return 0
	}
	a, _ := strconv.ParseFloat(matches[1], 64)
	b, _ := strconv.ParseFloat(matches[2], 64)
	c, _ := strconv.ParseFloat(matches[3], 64)
	return a + b + c
}

// sumFiveComponents суммирует пять чисел из строки "A+B/C/D+E".
func sumFiveComponents(s string) float64 {
	matches := cpuComponentsRe.FindStringSubmatch(s)
	if len(matches) < 6 {
		return 0
	}
	a, _ := strconv.ParseFloat(matches[1], 64)
	b, _ := strconv.ParseFloat(matches[2], 64)
	c, _ := strconv.ParseFloat(matches[3], 64)
	d, _ := strconv.ParseFloat(matches[4], 64)
	e, _ := strconv.ParseFloat(matches[5], 64)
	return a + b + c + d + e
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
		MaxPauseMS: stats[0].PauseTotalMS,
		MaxHeapMB:  stats[0].HeapGoalMB,
	}

	var totalPause, totalHeap, totalCPU float64
	for _, st := range stats {
		totalPause += st.PauseTotalMS
		totalHeap += st.HeapGoalMB
		totalCPU += st.CPUFraction
		if st.PauseTotalMS > s.MaxPauseMS {
			s.MaxPauseMS = st.PauseTotalMS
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

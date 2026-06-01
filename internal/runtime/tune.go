// Package runtime предоставляет функции настройки Go runtime.
// Управляет GOGC, GOMEMLIMIT, GOMAXPROCS, debug.SetGCPercent и SetPanicOnFault.
package runtime

import (
	"fmt"
	"math"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
)

// Settings описывает параметры Go runtime для настройки.
// Все поля необязательны — нулевые значения означают "не изменять".
type Settings struct {
	GOGC         int    // целевая загрузка heap (в процентах, -1 = отключить GC)
	GOMEMLIMIT   string // ограничение памяти (например "4GiB", "2048MB")
	GOMAXPROCS   int    // максимальное количество процессоров (0 = авто)
	GCPercent    int    // процент heap перед GC (синоним GOGC)
	PanicOnFault bool   // вызывать panic при fault
}

// Apply применяет настройки к Go runtime.
// Устанавливает GOGC, GOMEMLIMIT, GOMAXPROCS, GCPercent и PanicOnFault.
// Возвращает ошибку при невалидном значении GOMEMLIMIT.
func Apply(s Settings) error {
	// GOGC
	if s.GOGC > 0 || s.GOGC == -1 {
		debug.SetGCPercent(s.GOGC)
	}

	// GOMEMLIMIT
	if s.GOMEMLIMIT != "" {
		limit, err := parseBytes(s.GOMEMLIMIT)
		if err != nil {
			return fmt.Errorf("разбор GOMEMLIMIT %q: %w", s.GOMEMLIMIT, err)
		}
		debug.SetMemoryLimit(limit)
	}

	// GOMAXPROCS
	if s.GOMAXPROCS > 0 {
		runtime.GOMAXPROCS(s.GOMAXPROCS)
	}

	// GCPercent (синоним GOGC через debug.SetGCPercent)
	if s.GCPercent != 0 {
		debug.SetGCPercent(s.GCPercent)
	}

	// PanicOnFault
	if s.PanicOnFault {
		debug.SetPanicOnFault(true)
	}

	return nil
}

// RuntimeMetrics содержит текущие значения параметров Go runtime и статистику памяти.
type RuntimeMetrics struct {
	GOGC         int     `json:"gogc"`
	GOMEMLIMIT   int64   `json:"gome_mlimit"`
	GOMAXPROCS   int     `json:"gomaxprocs"`
	NumCPU       int     `json:"num_cpu"`
	HeapAllocMB  float64 `json:"heap_alloc_mb"`
	HeapSysMB    float64 `json:"heap_sys_mb"`
	NumGC        uint32  `json:"num_gc"`
	PauseTotalNS int64   `json:"pause_total_ns"`
	Mallocs      uint64  `json:"mallocs"`
	Frees        uint64  `json:"frees"`
}

// CurrentSettings возвращает текущие параметры runtime и статистику памяти.
// Читает GOGC, GOMEMLIMIT, GOMAXPROCS и MemStats.
func CurrentSettings() RuntimeMetrics {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	// debug.SetGCPercent(0) возвращает текущее значение без его изменения
	curGCPercent := debug.SetGCPercent(0)
	debug.SetGCPercent(curGCPercent) // восстанавливаем обратно

	return RuntimeMetrics{
		GOGC:         curGCPercent,
		GOMEMLIMIT:   debug.SetMemoryLimit(0), // возвращает текущий лимит
		GOMAXPROCS:   runtime.GOMAXPROCS(0),
		NumCPU:       runtime.NumCPU(),
		HeapAllocMB:  float64(m.HeapAlloc) / 1024 / 1024,
		HeapSysMB:    float64(m.HeapSys) / 1024 / 1024,
		NumGC:        m.NumGC,
		PauseTotalNS: int64(m.PauseTotalNs),
		Mallocs:      m.Mallocs,
		Frees:        m.Frees,
	}
}

// parseBytes — разбор строкового представления байт (например "4GiB", "1024MB")
func parseBytes(s string) (int64, error) {
	s = strings.TrimSpace(s)
	s = strings.ToUpper(s)

	// Определяем суффикс
	multiplier := int64(1)
	numStr := s

	switch {
	case strings.HasSuffix(s, "GIB"):
		multiplier = 1024 * 1024 * 1024
		numStr = strings.TrimSuffix(s, "GIB")
	case strings.HasSuffix(s, "GB"):
		multiplier = 1000 * 1000 * 1000
		numStr = strings.TrimSuffix(s, "GB")
	case strings.HasSuffix(s, "MIB"):
		multiplier = 1024 * 1024
		numStr = strings.TrimSuffix(s, "MIB")
	case strings.HasSuffix(s, "MB"):
		multiplier = 1000 * 1000
		numStr = strings.TrimSuffix(s, "MB")
	case strings.HasSuffix(s, "KIB"):
		multiplier = 1024
		numStr = strings.TrimSuffix(s, "KIB")
	case strings.HasSuffix(s, "KB"):
		multiplier = 1000
		numStr = strings.TrimSuffix(s, "KB")
	case strings.HasSuffix(s, "B"):
		numStr = strings.TrimSuffix(s, "B")
	}

	num, err := strconv.ParseFloat(strings.TrimSpace(numStr), 64)
	if err != nil {
		return 0, fmt.Errorf("не удалось разобрать число: %w", err)
	}

	result := num * float64(multiplier)
	if result > float64(math.MaxInt64) || result < float64(math.MinInt64) {
		return 0, fmt.Errorf("значение %q выходит за пределы int64", s)
	}

	return int64(result), nil
}

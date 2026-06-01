// Package analyzer парсит логи GODEBUG=gctrace=1 и pprof heap профили.
// Предоставляет функции для извлечения статистики сборки мусора и памяти.
package analyzer

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// HeapProfile содержит результат разбора pprof heap профиля.
// Все значения в мегабайтах (MB).
type HeapProfile struct {
	TotalAllocMB   float64 `json:"total_alloc_mb"`
	AllocMB        float64 `json:"alloc_mb"`
	FreeMB         float64 `json:"free_mb"`
	HeapAllocMB    float64 `json:"heap_alloc_mb"`
	HeapSysMB      float64 `json:"heap_sys_mb"`
	HeapIdleMB     float64 `json:"heap_idle_mb"`
	HeapInuseMB    float64 `json:"heap_inuse_mb"`
	HeapReleasedMB float64 `json:"heap_released_mb"`
	HeapObjects    uint64  `json:"heap_objects"`
	StackInuseMB   float64 `json:"stack_inuse_mb"`
	StackSysMB     float64 `json:"stack_sys_mb"`
	MSpanInuseMB   float64 `json:"mspan_inuse_mb"`
	MCacheInuseMB  float64 `json:"mcache_inuse_mb"`
	GCSysMB        float64 `json:"gc_sys_mb"`
	OtherSysMB     float64 `json:"other_sys_mb"`
	NextGCMB       float64 `json:"next_gc_mb"`
	PauseTotalMS   float64 `json:"pause_total_ms"`
	NumGC          uint32  `json:"num_gc"`
}

// ParsePprofHeap разбирает pprof heap профиль в текстовом формате.
// Поддерживает строки вида: heap_alloc: 12345678, heap_sys: 12345678, и т.д.
// Значения конвертируются из байт в MB.
func ParsePprofHeap(r io.Reader) (*HeapProfile, error) {
	profile := &HeapProfile{}
	scanner := bufio.NewScanner(r)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Пропускаем пустые строки и комментарии
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Разбиваем один раз: key: value
		idx := strings.IndexByte(line, ':')
		if idx < 0 {
			continue
		}
		key := line[:idx]
		valStr := strings.TrimSpace(line[idx+1:])

		// Разбор строк вида: heap_alloc: 12345678
		switch key {
		case "heap_alloc":
			profile.HeapAllocMB = parseBytesToMB(valStr)
		case "heap_sys":
			profile.HeapSysMB = parseBytesToMB(valStr)
		case "heap_idle":
			profile.HeapIdleMB = parseBytesToMB(valStr)
		case "heap_inuse":
			profile.HeapInuseMB = parseBytesToMB(valStr)
		case "heap_released":
			profile.HeapReleasedMB = parseBytesToMB(valStr)
		case "heap_objects":
			profile.HeapObjects = parseUint64(valStr)
		case "total_alloc":
			profile.TotalAllocMB = parseBytesToMB(valStr)
		case "alloc":
			profile.AllocMB = parseBytesToMB(valStr)
		case "free":
			profile.FreeMB = parseBytesToMB(valStr)
		case "stack_inuse":
			profile.StackInuseMB = parseBytesToMB(valStr)
		case "stack_sys":
			profile.StackSysMB = parseBytesToMB(valStr)
		case "mspan_inuse":
			profile.MSpanInuseMB = parseBytesToMB(valStr)
		case "mcache_inuse":
			profile.MCacheInuseMB = parseBytesToMB(valStr)
		case "gc_sys":
			profile.GCSysMB = parseBytesToMB(valStr)
		case "other_sys":
			profile.OtherSysMB = parseBytesToMB(valStr)
		case "next_gc":
			profile.NextGCMB = parseBytesToMB(valStr)
		case "pause_total":
			profile.PauseTotalMS = parseNSToMS(valStr)
		case "num_gc":
			v := parseUint64(valStr)
			if v <= math.MaxUint32 {
				profile.NumGC = uint32(v)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("чтение pprof: %w", err)
	}

	return profile, nil
}

// parseBytesToMB — конвертация строки с числом байт в MB
func parseBytesToMB(valStr string) float64 {
	val, err := strconv.ParseFloat(valStr, 64)
	if err != nil {
		return 0
	}
	return val / 1024 / 1024 // байты → MB
}

// parseNSToMS — конвертация строки с числом наносекунд в ms
func parseNSToMS(valStr string) float64 {
	val, err := strconv.ParseFloat(valStr, 64)
	if err != nil {
		return 0
	}
	return val / 1000000 // нс → мс
}

// parseUint64 — разбор строки как uint64
func parseUint64(valStr string) uint64 {
	val, err := strconv.ParseUint(valStr, 10, 64)
	if err != nil {
		return 0
	}
	return val
}

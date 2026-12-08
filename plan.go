package main

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"
)

const quantum = 100

type Interval struct {
	Label     string `json:"label"`
	LoadWh    int    `json:"loadWh"`
	RateCents int    `json:"rateCentsPerKwh"`
}

type Config struct {
	CapacityWh       int        `json:"capacityWh"`
	StartWh          int        `json:"startWh"`
	ChargeLimitWh    int        `json:"chargeLimitWh"`
	DischargeLimitWh int        `json:"dischargeLimitWh"`
	Efficiency       int        `json:"efficiencyPercent"`
	Intervals        []Interval `json:"intervals"`
}

type Step struct {
	Interval
	FromWh       int `json:"fromWh"`
	ToWh         int `json:"toWh"`
	ChargeGridWh int `json:"chargeGridWh"`
	DischargeWh  int `json:"dischargeLoadWh"`
	GridWh       int `json:"gridWh"`
	LossWh       int `json:"lossWh"`
}

type Report struct {
	CapacityWh          int    `json:"capacityWh"`
	InitialAndFinalWh   int    `json:"initialAndFinalWh"`
	Efficiency          int    `json:"efficiencyPercent"`
	BaselineMilliCents  int64  `json:"baselineMilliCents"`
	OptimizedMilliCents int64  `json:"optimizedMilliCents"`
	SavingsMilliCents   int64  `json:"savingsMilliCents"`
	LoadWh              int    `json:"loadWh"`
	GridWh              int    `json:"gridWh"`
	LossWh              int    `json:"lossWh"`
	Steps               []Step `json:"steps"`
}

type record struct {
	cost       int64
	throughput int
}

func validate(config Config) error {
	for _, field := range []struct {
		name                    string
		value, minimum, maximum int
	}{
		{"capacity", config.CapacityWh, quantum, 20_000},
		{"starting level", config.StartWh, 0, config.CapacityWh},
		{"charge limit", config.ChargeLimitWh, 0, 4000},
		{"discharge limit", config.DischargeLimitWh, 0, 4000},
	} {
		if field.value < field.minimum || field.value > field.maximum || field.value%quantum != 0 {
			return fmt.Errorf("%s must be a multiple of 100 Wh from %d to %d", field.name, field.minimum, field.maximum)
		}
	}
	if config.Efficiency < 60 || config.Efficiency > 100 || len(config.Intervals) < 1 || len(config.Intervals) > 72 {
		return errors.New("use 1 to 72 intervals and 60% to 100% efficiency")
	}
	for _, interval := range config.Intervals {
		if strings.TrimSpace(interval.Label) == "" || len(interval.Label) > 30 ||
			strings.ContainsFunc(interval.Label, unicode.IsControl) || interval.LoadWh < 0 ||
			interval.LoadWh > 50_000 || interval.RateCents < 0 || interval.RateCents > 1000 {
			return errors.New("each interval needs a label and bounded nonnegative load and tariff")
		}
	}
	return nil
}

func transition(interval Interval, from, to, efficiency int) Step {
	step := Step{Interval: interval, FromWh: from, ToWh: to}
	change := to - from
	if change > 0 {
		step.ChargeGridWh = (change*100 + efficiency - 1) / efficiency
		step.LossWh = step.ChargeGridWh - change
	} else if change < 0 {
		step.DischargeWh = -change * efficiency / 100
		step.LossWh = -change - step.DischargeWh
	}
	step.GridWh = interval.LoadWh + step.ChargeGridWh - step.DischargeWh
	return step
}

func states(size int) []record {
	values := make([]record, size)
	for index := range values {
		values[index].cost = math.MaxInt64
	}
	return values
}

func optimize(config Config) (Report, error) {
	if err := validate(config); err != nil {
		return Report{}, err
	}
	size := config.CapacityWh/quantum + 1
	start := config.StartWh / quantum
	current := states(size)
	current[start] = record{}
	parents := make([][]int, len(config.Intervals))
	for time, interval := range config.Intervals {
		next := states(size)
		parents[time] = make([]int, size)
		for from, previous := range current {
			if previous.cost == math.MaxInt64 {
				continue
			}
			lower := max(0, from-config.DischargeLimitWh/quantum)
			upper := min(size-1, from+config.ChargeLimitWh/quantum)
			for to := lower; to <= upper; to++ {
				step := transition(interval, from*quantum, to*quantum, config.Efficiency)
				if step.GridWh < 0 {
					continue
				}
				cost := previous.cost + int64(step.GridWh)*int64(interval.RateCents)
				throughput := previous.throughput + max(to-from, from-to)
				existing := next[to]
				if cost < existing.cost || (cost == existing.cost && throughput < existing.throughput) {
					next[to] = record{cost: cost, throughput: throughput}
					parents[time][to] = from
				}
			}
		}
		current = next
	}
	report := Report{CapacityWh: config.CapacityWh, InitialAndFinalWh: config.StartWh, Efficiency: config.Efficiency,
		OptimizedMilliCents: current[start].cost, Steps: make([]Step, len(config.Intervals))}
	to := start
	for time := len(config.Intervals) - 1; time >= 0; time-- {
		from := parents[time][to]
		step := transition(config.Intervals[time], from*quantum, to*quantum, config.Efficiency)
		report.Steps[time] = step
		report.BaselineMilliCents += int64(step.LoadWh) * int64(step.RateCents)
		report.LoadWh += step.LoadWh
		report.GridWh += step.GridWh
		report.LossWh += step.LossWh
		to = from
	}
	report.SavingsMilliCents = report.BaselineMilliCents - report.OptimizedMilliCents
	return report, nil
}

func sample(tariff string, efficiency, capacity int) (Config, error) {
	rates := []int{9, 9, 9, 16, 16, 18, 18, 23, 38, 38, 22, 12}
	load := []int{700, 600, 550, 850, 900, 900, 1000, 1150, 1500, 1550, 910, 760}
	if tariff != "peak" && tariff != "flat" {
		return Config{}, errors.New("choose peak or flat tariff")
	}
	intervals := make([]Interval, len(rates))
	for index, rate := range rates {
		if tariff == "flat" {
			rate = 20
		}
		intervals[index] = Interval{Label: fmt.Sprintf("%02d:00", 2*index), LoadWh: load[index], RateCents: rate}
	}
	return Config{capacity, min(800, capacity), 600, 900, efficiency, intervals}, nil
}

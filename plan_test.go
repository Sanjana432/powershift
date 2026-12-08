package main

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http/httptest"
	"testing"
)

func TestTwoIntervalsShiftEnergy(t *testing.T) {
	config := Config{200, 100, 100, 100, 100, []Interval{{"Night", 200, 10}, {"Peak", 200, 50}}}
	result, err := optimize(config)
	if err != nil || result.BaselineMilliCents != 12000 || result.OptimizedMilliCents != 8000 {
		t.Fatalf("expected 12000 → 8000: %+v, %v", result, err)
	}
	if result.Steps[0].GridWh != 300 || result.Steps[1].GridWh != 100 || result.Steps[1].ToWh != 100 {
		t.Fatal("grid flows or terminal level do not match")
	}
}

func TestEnergyConservationAndFlatTariff(t *testing.T) {
	for _, scenario := range []string{"peak", "flat"} {
		config, _ := sample(scenario, 90, 2400)
		result, err := optimize(config)
		if err != nil {
			t.Fatal(err)
		}
		position := config.StartWh
		for _, step := range result.Steps {
			if step.FromWh != position || step.ToWh < 0 || step.ToWh > config.CapacityWh || step.GridWh < 0 ||
				step.ToWh-step.FromWh > config.ChargeLimitWh || step.FromWh-step.ToWh > config.DischargeLimitWh {
				t.Fatalf("invalid schedule transition: %+v", step)
			}
			position = step.ToWh
		}
		if result.GridWh-result.LoadWh != result.LossWh || position != config.StartWh {
			t.Fatal("energy did not reconcile")
		}
		if scenario == "flat" && (result.SavingsMilliCents != 0 || result.LossWh != 0) {
			t.Fatal("flat tariff should not cycle")
		}
		if scenario == "peak" && result.SavingsMilliCents <= 0 {
			t.Fatal("peak scenario should save money")
		}
	}
}

func TestSmallOptimizationAgreesWithEnumeration(t *testing.T) {
	config := Config{200, 100, 200, 200, 83, []Interval{{"A", 200, 4}, {"B", 100, 50}, {"C", 300, 11}}}
	best := int64(math.MaxInt64)
	for a := 0; a <= 200; a += 100 {
		for b := 0; b <= 200; b += 100 {
			before := []int{100, a, b}
			after := []int{a, b, 100}
			var cost int64
			valid := true
			for index, interval := range config.Intervals {
				step := transition(interval, before[index], after[index], config.Efficiency)
				valid = valid && step.GridWh >= 0
				cost += int64(step.GridWh * interval.RateCents)
			}
			if valid {
				best = min(best, cost)
			}
		}
	}
	result, err := optimize(config)
	if err != nil || result.OptimizedMilliCents != best {
		t.Fatalf("selected plan: %+v, exhaustive optimum %d, error %v", result, best, err)
	}
}

func TestAPIAndCLIShareOptimizer(t *testing.T) {
	var output bytes.Buffer
	if err := run([]string{"demo", "peak"}, &output); err != nil {
		t.Fatal(err)
	}
	var cli, api Report
	if err := json.Unmarshal(output.Bytes(), &cli); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	router().ServeHTTP(response, httptest.NewRequest("GET", "/api/plan?tariff=peak", nil))
	if err := json.Unmarshal(response.Body.Bytes(), &api); err != nil || response.Code != 200 ||
		api.SavingsMilliCents != cli.SavingsMilliCents {
		t.Fatalf("HTTP differs from CLI: %s %v", response.Body, err)
	}
}

func TestInvalidPowerLimits(t *testing.T) {
	config, _ := sample("peak", 90, 2400)
	config.ChargeLimitWh = 225
	if _, err := optimize(config); err == nil {
		t.Fatal("accepted a fractional state step")
	}
}

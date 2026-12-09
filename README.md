# PowerShift

PowerShift compares grid costs with and without a simulated battery. Its Go optimizer plans the dispatch for a known load and tariff, then shows the resulting grid imports, stored energy, and conversion losses.

## Run

Use Go 1.24 or newer.

~~~sh
go run . serve
go run . demo peak
go run . demo flat
go test ./...
~~~

Open [the scheduling workbench](http://127.0.0.1:8214/). Compare peak pricing with flat pricing while holding load and capacity fixed. Under peak pricing the schedule can charge early and discharge into expensive intervals. With the bundled flat rate, the optimizer avoids cycling and the estimated saving is zero. The start and end levels match in both cases.

## Plan with a different tariff

Use `go run . plan profile.json` with up to 72 consecutive intervals:

~~~json
{
  "capacityWh": 200,
  "startWh": 100,
  "chargeLimitWh": 100,
  "dischargeLimitWh": 100,
  "efficiencyPercent": 100,
  "intervals": [
    {"label":"Night","loadWh":200,"rateCentsPerKwh":10},
    {"label":"Peak","loadWh":200,"rateCentsPerKwh":50}
  ]
}
~~~

Capacity, starting level, and per-interval charge and discharge limits use 100 Wh steps in stored energy. The same integer efficiency applies in each direction. Grid energy rounds up on charging and battery delivery rounds down on discharge. Export is outside the model.

## Optimization

The dynamic program stores the lowest cost for each interval and possible storage level. It reconstructs the cheapest feasible schedule that ends at the starting level. Equal-cost paths prefer lower battery throughput. The engine multiplies imported Wh by cents per kWh to produce integer milli-cents. The dashboard shows up to five decimal places in dollars so the displayed savings reconcile with both totals.

The sample uses a known day of fictional load and energy rates. The model omits export payments, degradation, forecast error and demand charges. Tests compare the optimizer with exhaustive enumeration on a small case and verify terminal storage, cost, capacity, and energy conservation.

[Engineering walkthrough](ENGINEERING.md) covers a reproducible comparison, the expected evidence, and the model boundary.

# Engineering walkthrough

## Reproduce the comparison

Use the [README setup](README.md) to start the bundled demo and run the checks.

Replay the peak and flat price fixtures with the same battery and initial charge. Compare the schedule to the no-dispatch baseline.

## Verify the result

Peak pricing saves $0.45825 in the sample. Flat pricing has no modeled savings. Both enforce the same 800 Wh terminal charge.

## Explain the tradeoff

The discrete optimizer trades search size for a bounded exact result. Round-trip efficiency, battery degradation, forecast uncertainty, and demand charges change real dispatch economics.

# Run the recorded AstroGo comparison

The retained bundle includes 36 Horizons tables, the kernels, the IERS
bulletin, and `FETCHED.md`. The checker verifies the receipt and files
against [the original digests](fixture/inputs.sha256).

```sh
export ASTRO_COMPARISON_DIR="/path/to/astrogo-comparison-2026-12-05"
game run astrogo-deviation-check
game run astrogo-deviation
```

Copy the bundle together when moving machines. The outbound Celestial
notes contain the fetch recipe and adapter in
`docs/astrogo-comparison/README.md`. A fresh IERS bulletin can differ
from the original bytes.

The first target needs no research data. The second reports 180 pointing
and 32 clock comparisons and writes `rc-pointing.csv` and `rc-clocks.csv`
in the data directory. Clock operands have round-trip precision.

Celestial uses Horizons directions to check its local rotation. AstroGo
computes full pointing from DE440s, and Horizons used DE441. Research
data processing is offline. Cache Go 1.27 and the pinned modules first.

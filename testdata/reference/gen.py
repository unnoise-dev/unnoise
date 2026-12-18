#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.12"
# dependencies = ["numpy==2.4.*", "scipy==1.17.*", "statsmodels==0.14.*"]
# ///
"""Regenerate M0 reference fixtures with SciPy 1.17 and statsmodels 0.14.

Run with `uv run testdata/reference/gen.py`; uv builds the pinned environment. JSON uses no timestamps
or platform metadata so regenerating it produces the same bytes.
"""

import json
from pathlib import Path

import numpy as np
import scipy
from scipy import stats
import statsmodels
from statsmodels.stats.multitest import multipletests


def main():
    assert scipy.__version__.startswith("1.17."), scipy.__version__
    assert statsmodels.__version__.startswith("0.14."), statsmodels.__version__
    fixtures = {
        "versions": {"scipy": "1.17", "statsmodels": "0.14"},
        "mcnemar": [
            {"b": b, "c": c, "p": float(stats.binomtest(b, b + c).pvalue)
             if b + c else 1.0}
            for b, c in [(0, 0), (0, 1), (0, 8), (3, 12), (12, 3),
                         (5, 5), (50, 70), (400, 600), (4900, 5100), (0, 2000)]
        ],
        "holm": [
            {"p": ps, "adjusted": multipletests(ps, method="holm")[1].tolist()}
            for ps in [[0.01, 0.04, 0.03, 0.002], [1.0, 0.0, 0.5, 0.5],
                       [0.03, 0.03, 0.03], [0.9], [0.001, 0.9, 0.8, 0.7]]
        ],
        "signflip": [],
        "cohen": [],
    }
    for ds in [[0.0, 0.0], [0.25, 0.25], [0.0] * 6, [0.25] * 8,
               [-0.5, 0.25, 0.5, 0.0], [-0.75, -0.5, -0.25, 0.125, 0.25, 0.5],
               [0.125, 0.25, 0.0, 0.375, -0.125, 0.5, 0.25, 0.125],
               [-0.125] * 4 + [0.25] * 12,
               [0.13, -0.27, 0.08, 0.36, -0.19, 0.42, 0.11]]:
        ds = np.asarray(ds, dtype=float)
        result = stats.permutation_test(
            (np.zeros_like(ds), ds),
            lambda base, head, axis: np.mean(head - base, axis=axis),
            permutation_type="samples", n_resamples=np.inf,
            alternative="two-sided",
        )
        fixtures["signflip"].append({"deltas": ds.tolist(), "p": float(result.pvalue)})
    for ds in [[-0.5, 0.25, 0.5, 0.0], [1.0, 2.0, 3.0, 4.0],
               [-0.8, -0.3, -0.2, 0.1, 0.2], [-1.0, 0.0, 1.0]]:
        fixtures["cohen"].append({
            "deltas": ds, "dz": float(np.mean(ds) / np.std(ds, ddof=1))
        })
    rng = np.random.default_rng(20261217)
    base = rng.normal(0.5, 0.1, 500)
    head = base + rng.normal(0.02, 0.1, 500)
    ds = head - base
    se = stats.sem(ds)
    lo, hi = stats.t.interval(0.95, len(ds) - 1, loc=np.mean(ds), scale=se)
    fixtures["paired_t"] = {
        "base": base.tolist(), "head": head.tolist(),
        "mean": float(np.mean(ds)), "lo": float(lo), "hi": float(hi),
        "critical": float(stats.t.ppf(0.975, len(ds) - 1)),
    }
    path = Path(__file__).with_name("stats.json")
    path.write_text(json.dumps(fixtures, indent=2, allow_nan=False) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()

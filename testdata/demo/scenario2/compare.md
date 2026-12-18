<!-- unnoise -->
## unnoise: fail (1 failure, 4 warnings)

Gating family: 5 members. Adjusted confidence: 0.99. Min effect: 0.030.

| id | n | delta | interval | verdict | note |
| --- | ---: | ---: | --- | --- | --- |
| demo/correctness/overall | 200 | -0.019 | [-0.041, +0.001] | inconclusive | already past the planned 169 cases; the change is likely between 0 and min\_effect |
| demo/correctness/category=billing | 63 | -0.007 | [-0.035, +0.022] | inconclusive | add about 36 cases and analyze together (99 total) |
| demo/correctness/category=orders | 63 | -0.005 | [-0.034, +0.024] | inconclusive | add about 40 cases and analyze together (103 total) |
| demo/correctness/category=refunds | 12 | -0.320 | [-0.363, -0.278] | regressed | small sample: exact sign-flip test |
| demo/correctness/category=support | 62 | +0.014 | [-0.012, +0.040] | inconclusive | add about 20 cases and analyze together (82 total) |

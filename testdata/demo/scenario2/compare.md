<!-- unnoise -->
## unnoise: fail (1 failure, 4 warnings)

Gating family: 5 members. Adjusted confidence: 0.99. Min effect: 0.030.

| id | n | delta | interval | verdict | note |
| --- | ---: | ---: | --- | --- | --- |
| demo/correctness/overall | 200 | -0.019 | [-0.041, +0.001] | inconclusive | add about 16 cases and analyze together (216 total) |
| demo/correctness/category=billing | 63 | -0.007 | [-0.035, +0.022] | inconclusive | add about 68 cases and analyze together (131 total) |
| demo/correctness/category=orders | 63 | -0.005 | [-0.034, +0.024] | inconclusive | add about 73 cases and analyze together (136 total) |
| demo/correctness/category=refunds | 12 | -0.320 | [-0.363, -0.278] | regressed | small sample: exact sign-flip test |
| demo/correctness/category=support | 62 | +0.014 | [-0.012, +0.040] | inconclusive | add about 46 cases and analyze together (108 total) |

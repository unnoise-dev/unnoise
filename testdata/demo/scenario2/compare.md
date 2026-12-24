<!-- unnoise -->
## unnoise: fail (1 failure, 4 warnings)

Gating family: 5 members. Adjusted confidence: 0.99. Min effect: 0.030.

| id | n | delta | interval | verdict | note |
| --- | ---: | ---: | --- | --- | --- |
| demo/correctness/overall | 200 | -0.019 | [-0.041, +0.001] | inconclusive | 200 cases can detect changes of about 0.031 or more; detecting 0.03 (min\_effect) needs about 216 in total |
| demo/correctness/category=billing | 63 | -0.007 | [-0.035, +0.022] | inconclusive | 63 cases can detect changes of about 0.044 or more; detecting 0.03 (min\_effect) needs about 131 in total |
| demo/correctness/category=orders | 63 | -0.005 | [-0.034, +0.024] | inconclusive | 63 cases can detect changes of about 0.045 or more; detecting 0.03 (min\_effect) needs about 136 in total |
| demo/correctness/category=refunds | 12 | -0.320 | [-0.363, -0.278] | regressed | small sample: exact sign-flip test |
| demo/correctness/category=support | 62 | +0.014 | [-0.012, +0.040] | inconclusive | 62 cases can detect changes of about 0.04 or more; detecting 0.03 (min\_effect) needs about 108 in total |

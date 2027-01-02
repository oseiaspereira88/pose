---
spec: pose-estimate-capacity-scenarios
category: added
breaking: false
---
`pose estimate --implementers N --reviewers N` simulates the remaining work with that many slots for each role, following dependencies and the review policy. `--reduce-by N%` finds the smallest added capacity that cuts the time by that much, or says that none does. The output names the activities that most often decide the date, and marks a concurrency without history as a scenario.

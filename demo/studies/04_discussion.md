---
title: "04. Empirical Results & Discussion"
kicker: "Phase 4: Synthesis & Benchmarks"
description: "Quantitative trajectory benchmarks and discussion of empirical findings."
---

## 1. Empirical Results & Trajectory Benchmarks

Quantitative evaluation over 420m subterranean test courses:

| Mode | Distance | ATE RMSE | Max Drift | Processing Latency | CPU Load |
|---|---|---|---|---|---|
| Pure VIO Baseline | 420m | 0.384m | 1.12m | 18.2ms | 28% |
| LiDAR-Inertial Only | 420m | 0.142m | 0.31m | 24.5ms | 34% |
| **Full Hybrid Fusion** | 420m | **0.038m** | **0.08m** | 28.1ms | 41% |

## 2. Analysis & Synthesis

The multi-modal architecture achieves a **73.2% reduction in Absolute Trajectory Error (ATE)** compared to baseline stereo VIO. Even during intentional camera occlusion periods (5 seconds of zero visual features), the combination of point-to-plane LiDAR residuals and on-manifold IMU factors kept global drift below 0.08m.

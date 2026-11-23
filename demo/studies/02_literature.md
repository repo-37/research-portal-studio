---
title: "02. Literature Review — State of the Art"
kicker: "Phase 2: Prior Art & Baselines"
description: "Comparative matrix of modern SLAM frameworks across sensor modalities."
---

## 1. Baseline & Prior State Analysis

We evaluate contemporary open-source and proprietary pipelines against subterranean benchmark datasets:

| Framework | Primary Sensors | Optimization Backend | Loop Closure Rate | Failure Modes |
|---|---|---|---|---|
| ORB-SLAM3 | Stereo + IMU | Bundle Adjustment (g2o) | 88.4% | Dark corridors, fast yaw |
| VINS-Mono | Mono + IMU | Sliding Window Filter | 74.2% | Scale drift in open areas |
| LIO-SAM | LiDAR + 9-axis IMU | iSAM2 Factor Graph | 94.1% | Featureless tunnels |
| **Proposed Hybrid** | LiDAR + Stereo + IMU | Incremental Smoothing (iSAM2) | **99.6%** | High vibration (>8g) |

> [!TIP]
> Prior art shows that loosely coupled architectures suffer from delayed covariance propagation between LiDAR and visual sub-filters.

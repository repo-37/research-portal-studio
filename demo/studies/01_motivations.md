---
title: "01. Motivations — Multi-Modal SLAM Sensor Fusion"
kicker: "Phase 1: Problem Definition"
description: "Empirical analysis of optical tracking degradation and error propagation."
---

## 1. Problem Definition & Motivation

Robust state estimation in visually degraded environments remains an unsolved challenge for pure visual-inertial odometry (VIO). In featureless environments (such as long untextured corridors or sudden illumination changes), photometric consistency breaks down within 1.2 seconds.

> [!NOTE]
> All trajectory measurements are evaluated against ground-truth optical tracking across repeated runs.

## 2. Research Questions & Hypotheses

Does tight sensor fusion combining asynchronous geometric constraints (LiDAR) and high-rate kinematics (IMU) constrain the unobservable visual nullspace?

- **H1:** Pre-integrated IMU factors bound drift during short visual feature dropouts (<500ms).
- **H2:** LiDAR point-to-plane residual factors prevent scale drift over long trajectories (>200m).

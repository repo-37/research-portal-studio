---
title: "03. Multi-Modal Fusion Architecture"
kicker: "Phase 3: System Design"
description: "Tightly coupled factor graph design and asynchronous hardware timestamping."
---

## 1. Experimental Methodology & System Pipeline

The system architecture synchronizes three sensor streams into a centralized factor graph optimizer:

```mermaid
graph TD
    LiDAR["10Hz LiDAR Pointcloud"] --> Deskew["IMU-Aided Motion Deskewing"]
    Stereo["30Hz Stereo Camera"] --> KLT["Adaptive KLT Feature Tracking"]
    IMU["200Hz 6-DoF IMU"] --> PreInt["On-Manifold Preintegration"]

    Deskew --> P2P["Point-to-Plane Factors"]
    KLT --> Reproj["Reprojection Error Factors"]
    PreInt --> Kinematic["Between-Keyframe IMU Factors"]

    P2P --> iSAM2["iSAM2 Incremental Factor Graph Engine"]
    Reproj --> iSAM2
    Kinematic --> iSAM2

    iSAM2 --> State["6-DoF Pose & Velocity Estimation"]
```

## 2. ASCII Pipeline Topology

```text
┌─────────────────┐       ┌─────────────────┐       ┌─────────────────┐
│  Stereo Visual  │       │  Solid-State    │       │  Tactical IMU   │
│   (30Hz / KLT)  │       │  LiDAR (10Hz)   │       │  (200Hz PreInt) │
└────────┬────────┘       └────────┬────────┘       └────────┬────────┘
         │                         │                         │
         ▼                         ▼                         ▼
┌─────────────────────────────────────────────────────────────────────┐
│                 iSAM2 Tightly Coupled Optimization                  │
└──────────────────────────────────┬──────────────────────────────────┘
                                   │
                                   ▼
                      [Optimal 6-DoF Trajectory]
```

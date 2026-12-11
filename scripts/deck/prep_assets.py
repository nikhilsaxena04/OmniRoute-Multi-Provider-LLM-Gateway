#!/usr/bin/env python3
import os, glob, shutil
import numpy as np
from PIL import Image

ASSETS_DIR = os.path.join(os.path.dirname(__file__), "assets")
OUT_DIR = os.path.join(ASSETS_DIR, "png")
os.makedirs(OUT_DIR, exist_ok=True)


def save_png(img: Image.Image, name: str) -> str:
    out = os.path.join(OUT_DIR, f"{name}.png")
    img.save(out, "PNG", optimize=False, compress_level=6)
    return out


def bayer_matrix(n: int) -> np.ndarray:
    """Recursive ordered Bayer integer matrix [0..n*n-1]."""
    if n == 2:
        return np.array([[0, 2], [3, 1]], dtype=np.float32)
    sub = bayer_matrix(n // 2)
    return np.block([[4 * sub, 4 * sub + 2], [4 * sub + 3, 4 * sub + 1]])


# 1. Copy/prepare all captured UI PNGs strictly losslessly
for p in sorted(glob.glob(os.path.join(ASSETS_DIR, "*.png"))):
    base = os.path.splitext(os.path.basename(p))[0]
    shutil.copyfile(p, os.path.join(OUT_DIR, f"{base}.png"))

before_3x_path = os.path.join(ASSETS_DIR, "before_console_3x.png")
crop_42ms_3x_path = os.path.join(ASSETS_DIR, "crop_before_42ms_3x.png")
if os.path.exists(before_3x_path):
    shutil.copyfile(before_3x_path, os.path.join(OUT_DIR, "before_console.png"))
if os.path.exists(crop_42ms_3x_path):
    shutil.copyfile(crop_42ms_3x_path, os.path.join(OUT_DIR, "crop_before_42ms.png"))

embedder_path = os.path.join(ASSETS_DIR, "embedder_cards.png")
if os.path.exists(embedder_path):
    im = Image.open(embedder_path).convert("RGBA")
    w, h = im.size
    save_png(im.crop((0, 0, int(w * 0.495), h)), "crop_embedder_local")

# 2. Pre-render 8 smooth 2x (3840x2160) dark radial-glow backgrounds as lossless PNGs.
# Analytical C-infinity blurred glow & dot halo evaluated in float32, followed strictly
# AFTER blur by 8x8 ordered Bayer dithering so gradients show zero banding at 100% zoom
# while compressing cleanly inside the PDF.
GLOW_POSITIONS = [
    (0.70, 0.42, 0.13),  # 01 Cover (fallback)
    (0.24, 0.72, 0.11),  # 02 Problem
    (0.58, 0.48, 0.12),  # 03 Insight
    (0.50, 0.22, 0.12),  # 04 Walkthrough
    (0.32, 0.42, 0.11),  # 05 Under the hood
    (0.78, 0.62, 0.12),  # 06 Trust
    (0.20, 0.34, 0.11),  # 07 Ship quality
    (0.50, 0.54, 0.14),  # 08 Close
]

W2X, H2X = 3840, 2160
BASE_R, BASE_G, BASE_B = 7.0, 8.0, 10.0
VERM_R, VERM_G, VERM_B = 232.0, 83.0, 37.0

xs = np.arange(W2X, dtype=np.float32)
ys = np.arange(H2X, dtype=np.float32)[:, None]

vx = (xs / (W2X - 1) - 0.5) * 2.0
vy = (ys / (H2X - 1) - 0.5) * 2.0
vdist = np.minimum(1.0, (vx * vx + vy * vy) * 0.40)
vig = 1.0 - 0.32 * vdist

period = 36.0
dx_dot = np.abs((xs % period) - period * 0.5)
dy_dot = np.abs((ys % period) - period * 0.5)
dot_r2 = dx_dot * dx_dot + dy_dot * dy_dot
dot_shape = np.exp(-dot_r2 / 3.2).astype(np.float32)

b8 = (bayer_matrix(8) / 64.0) - (31.5 / 64.0)
bayer_full = np.tile(b8, (H2X // 8, W2X // 8)).astype(np.float32)

for idx, (gx_frac, gy_frac, alpha_peak) in enumerate(GLOW_POSITIONS, start=1):
    cx, cy = gx_frac * W2X, gy_frac * H2X
    rx, ry = W2X * 0.42, H2X * 0.54

    dx = (xs - cx) / rx
    dy = (ys - cy) / ry
    d2 = dx * dx + dy * dy

    glow = np.exp(-1.5 * d2) * alpha_peak + np.exp(-0.5 * d2) * (alpha_peak * 0.28)
    dot_mask = np.exp(-1.45 * d2)
    dot_add = np.where(dot_mask > 0.045, 22.0 * dot_mask * dot_shape, 0.0)

    rf = BASE_R * vig + (VERM_R - BASE_R) * glow + dot_add * 1.15
    gf = BASE_G * vig + (VERM_G - BASE_G) * glow + dot_add * 0.85
    bf = BASE_B * vig + (VERM_B - BASE_B) * glow + dot_add * 0.78

    rgb = np.empty((H2X, W2X, 3), dtype=np.uint8)
    rgb[:, :, 0] = np.clip(np.rint(rf + bayer_full), 0, 255).astype(np.uint8)
    rgb[:, :, 1] = np.clip(np.rint(gf + bayer_full), 0, 255).astype(np.uint8)
    rgb[:, :, 2] = np.clip(np.rint(bf + bayer_full), 0, 255).astype(np.uint8)

    save_png(Image.fromarray(rgb, "RGB"), f"bg_{idx:02d}")

print("Prepared 2x lossless 8x8 Bayer-dithered backgrounds and 3x/4x lossless PNG UI crops in", OUT_DIR)

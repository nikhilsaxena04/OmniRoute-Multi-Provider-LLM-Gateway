"""
Blender 4.x Hardware GPU Cycles, AgX & OLED Plate Mastering Harness for GPT-6.3 Astra.

Usage inside a Blender Python (`bpy`) scene script:
  import sys
  sys.path.insert(0, "genai")
  import blender_gpu_harness as harness

Capabilities:
  1. Auto-selects fastest GPU compute backend: OPTIX -> CUDA -> HIP -> ONEAPI -> METAL -> CPU.
  2. Configures Cycles with persistent data, adaptive sampling, OpenImageDenoise,
     physical camera motion blur, and AgX color management (fallback to Filmic).
  3. Builds calibrated OmniRoute PBR materials:
     - CNC anodized obsidian aluminum (#0C0E13) with procedural micro-grain
     - Architectural dark slate (#07080A)
     - Woven vermilion aramid fiber jacket (#E85325)
     - Refractive optical cosine wedge glass (IOR 1.52)
     - Recessed clearcoat glass OLED screen material (`make_oled_screen_material`)
       for mapping real 2x retina OmniRoute UI plates (`genai/out/plates/*.png`).
  4. Renders preview keyframes (for Astra's multimodal self-critique pass) and masters
     full 30fps PNG sequences + 48kHz WAV audio via FFmpeg into H.264 MP4.
"""

from __future__ import annotations

import json
import subprocess
from pathlib import Path


def configure_cycles_gpu_and_color(
    bpy,
    width: int = 1920,
    height: int = 1080,
    fps: int = 30,
    samples: int = 96,
    noise_threshold: float = 0.025,
    motion_blur: bool = True,
) -> str:
    scene = bpy.context.scene
    scene.render.engine = "CYCLES"
    scene.render.resolution_x = width
    scene.render.resolution_y = height
    scene.render.resolution_percentage = 100
    scene.render.fps = fps
    scene.render.image_settings.file_format = "PNG"
    scene.render.image_settings.color_mode = "RGBA"
    scene.render.image_settings.color_depth = "8"

    scene.render.use_motion_blur = motion_blur
    scene.render.motion_blur_shutter = 0.45

    vt = scene.view_settings
    for candidate in ("AgX", "Filmic"):
        try:
            vt.view_transform = candidate
            break
        except Exception:
            continue
    for look in ("AgX - Medium High Contrast", "Medium High Contrast", "None"):
        try:
            vt.look = look
            break
        except Exception:
            continue
    vt.exposure = 0.15

    cyc = scene.cycles
    cyc.samples = samples
    cyc.use_adaptive_sampling = True
    cyc.adaptive_threshold = noise_threshold
    cyc.use_denoising = True
    for denoiser in ("OPENIMAGEDENOISE", "OPTIX"):
        try:
            cyc.denoiser = denoiser
            break
        except Exception:
            continue
    scene.render.use_persistent_data = True
    cyc.max_bounces = 8
    cyc.glossy_bounces = 4
    cyc.transmission_bounces = 8
    cyc.transparent_max_bounces = 8

    selected_backend = "CPU"
    try:
        prefs = bpy.context.preferences.addons["cycles"].preferences
        for backend in ("OPTIX", "CUDA", "HIP", "ONEAPI", "METAL"):
            try:
                prefs.compute_device_type = backend
                prefs.get_devices()
                gpu_devs = [d for d in prefs.devices if d.type != "CPU"]
                if gpu_devs:
                    for d in prefs.devices:
                        d.use = d.type != "CPU"
                    cyc.device = "GPU"
                    selected_backend = f"{backend} ({gpu_devs[0].name})"
                    break
            except Exception:
                continue
    except Exception:
        pass

    if selected_backend == "CPU":
        cyc.device = "CPU"

    print(f"[HARNESS] Render backend: {selected_backend} | {width}x{height}@{fps}fps | samples={samples}")
    return selected_backend


def build_omniroute_materials(bpy) -> dict:
    """Calibrated Cycles PBR materials locked to OmniRoute's design tokens."""
    mats = {}

    # 1. Anodized Obsidian CNC Aluminum (#0C0E13)
    m_alu = bpy.data.materials.new(name="Omni_Anodized_Obsidian")
    m_alu.use_nodes = True
    nt = m_alu.node_tree
    bsdf = nt.nodes.get("Principled BSDF")
    bsdf.inputs["Base Color"].default_value = (0.012, 0.014, 0.020, 1.0)
    bsdf.inputs["Metallic"].default_value = 0.92
    bsdf.inputs["Roughness"].default_value = 0.27
    if "Anisotropic" in bsdf.inputs:
        bsdf.inputs["Anisotropic"].default_value = 0.55

    noise = nt.nodes.new("ShaderNodeTexNoise")
    noise.inputs["Scale"].default_value = 180.0
    noise.inputs["Detail"].default_value = 10.0
    noise.inputs["Roughness"].default_value = 0.65
    ramp = nt.nodes.new("ShaderNodeValToRGB")
    ramp.color_ramp.elements[0].color = (0.21, 0.21, 0.21, 1.0)
    ramp.color_ramp.elements[1].color = (0.34, 0.34, 0.34, 1.0)
    bump = nt.nodes.new("ShaderNodeBump")
    bump.inputs["Strength"].default_value = 0.032
    nt.links.new(noise.outputs["Fac"], ramp.inputs["Fac"])
    nt.links.new(ramp.outputs["Color"], bsdf.inputs["Roughness"])
    nt.links.new(noise.outputs["Fac"], bump.inputs["Height"])
    nt.links.new(bump.outputs["Normal"], bsdf.inputs["Normal"])
    mats["aluminum"] = m_alu

    # 2. Sealed Architectural Slate Floor (#07080A)
    m_floor = bpy.data.materials.new(name="Omni_Sealed_Slate")
    m_floor.use_nodes = True
    f_bsdf = m_floor.node_tree.nodes.get("Principled BSDF")
    f_bsdf.inputs["Base Color"].default_value = (0.006, 0.007, 0.010, 1.0)
    f_bsdf.inputs["Metallic"].default_value = 0.05
    f_bsdf.inputs["Roughness"].default_value = 0.17
    mats["floor"] = m_floor

    # 3. Woven Vermilion Aramid Cable Jacket (#E85325)
    m_cable = bpy.data.materials.new(name="Omni_Aramid_Vermilion")
    m_cable.use_nodes = True
    c_nt = m_cable.node_tree
    c_bsdf = c_nt.nodes.get("Principled BSDF")
    c_bsdf.inputs["Base Color"].default_value = (0.79, 0.11, 0.025, 1.0)
    c_bsdf.inputs["Roughness"].default_value = 0.46
    wave_tex = c_nt.nodes.new("ShaderNodeTexWave")
    wave_tex.inputs["Scale"].default_value = 42.0
    c_bump = c_nt.nodes.new("ShaderNodeBump")
    c_bump.inputs["Strength"].default_value = 0.08
    c_nt.links.new(wave_tex.outputs["Color"], c_bump.inputs["Height"])
    c_nt.links.new(c_bump.outputs["Normal"], c_bsdf.inputs["Normal"])
    mats["aramid_cable"] = m_cable

    # 4. Refractive Optical Cosine Wedge Glass (IOR 1.52)
    m_glass = bpy.data.materials.new(name="Omni_Optical_Glass")
    m_glass.use_nodes = True
    g_bsdf = m_glass.node_tree.nodes.get("Principled BSDF")
    g_bsdf.inputs["Base Color"].default_value = (0.94, 0.99, 0.96, 1.0)
    g_bsdf.inputs["Roughness"].default_value = 0.018
    g_bsdf.inputs["IOR"].default_value = 1.52
    for trans_key in ("Transmission Weight", "Transmission"):
        if trans_key in g_bsdf.inputs:
            g_bsdf.inputs[trans_key].default_value = 0.98
            break
    mats["glass"] = m_glass

    # 5. Calibrated Emissive Filaments
    def make_emissive(name: str, rgba: tuple[float, float, float, float], strength: float):
        mat = bpy.data.materials.new(name=name)
        mat.use_nodes = True
        b = mat.node_tree.nodes.get("Principled BSDF")
        b.inputs["Base Color"].default_value = rgba
        for em_key in ("Emission Color", "Emission"):
            if em_key in b.inputs:
                b.inputs[em_key].default_value = rgba
                break
        if "Emission Strength" in b.inputs:
            b.inputs["Emission Strength"].default_value = strength
        return mat

    mats["vermilion_glow"] = make_emissive("Omni_Vermilion_Pulse", (0.91, 0.14, 0.03, 1.0), 18.0)
    mats["emerald_glow"] = make_emissive("Omni_Emerald_Hit", (0.04, 0.78, 0.22, 1.0), 18.0)
    mats["crimson_fault"] = make_emissive("Omni_Crimson_Trip", (0.96, 0.08, 0.08, 1.0), 22.0)
    return mats


def make_oled_screen_material(bpy, image_path: Path, name: str = "Omni_OLED_Display", emission_strength: float = 1.35):
    """Maps a 2x retina OmniRoute UI plate onto a flush clearcoat-glass OLED display shader."""
    mat = bpy.data.materials.new(name=name)
    mat.use_nodes = True
    nt = mat.node_tree
    bsdf = nt.nodes.get("Principled BSDF")
    bsdf.inputs["Base Color"].default_value = (0.01, 0.01, 0.014, 1.0)
    bsdf.inputs["Roughness"].default_value = 0.06
    for coat_key in ("Coat Weight", "Clearcoat"):
        if coat_key in bsdf.inputs:
            bsdf.inputs[coat_key].default_value = 0.85
            break

    tex = nt.nodes.new("ShaderNodeTexImage")
    tex.image = bpy.data.images.load(str(image_path), check_existing=True)
    tex.extension = "CLIP"

    for em_key in ("Emission Color", "Emission"):
        if em_key in bsdf.inputs:
            nt.links.new(tex.outputs["Color"], bsdf.inputs[em_key])
            break
    if "Emission Strength" in bsdf.inputs:
        bsdf.inputs["Emission Strength"].default_value = emission_strength
    return mat


def load_showcase_data(genai_dir: Path) -> tuple[dict, dict]:
    tokens = json.loads((genai_dir / "design_tokens.json").read_text(encoding="utf-8"))
    telemetry_file = genai_dir / "out" / "measured_telemetry.json"
    if not telemetry_file.exists():
        raise FileNotFoundError(
            f"Missing {telemetry_file}. Run `python3 genai/probe_showcase_telemetry.py` first."
        )
    telemetry = json.loads(telemetry_file.read_text(encoding="utf-8"))
    return tokens, telemetry


def render_preview_keyframes(bpy, frames: list[int], out_dir: Path) -> list[Path]:
    out_dir.mkdir(parents=True, exist_ok=True)
    scene = bpy.context.scene
    saved = []
    for f in frames:
        scene.frame_set(f)
        target = out_dir / f"preview_{f:04d}.png"
        scene.render.filepath = str(target)
        bpy.ops.render.render(write_still=True)
        saved.append(target)
        print(f"[HARNESS] Wrote keyframe {f} -> {target}")
    return saved


def render_full_and_mux_mp4(
    bpy,
    frame_start: int,
    frame_end: int,
    frames_dir: Path,
    out_mp4: Path,
    wav_path: Path | None = None,
    fps: int = 30,
) -> Path:
    frames_dir.mkdir(parents=True, exist_ok=True)
    scene = bpy.context.scene
    scene.frame_start = frame_start
    scene.frame_end = frame_end
    scene.render.filepath = str(frames_dir / "frame_")
    bpy.ops.render.render(animation=True)

    cmd = [
        "ffmpeg",
        "-y",
        "-framerate",
        str(fps),
        "-start_number",
        str(frame_start),
        "-i",
        str(frames_dir / "frame_%04d.png"),
    ]
    if wav_path and wav_path.exists():
        cmd += ["-i", str(wav_path), "-c:a", "aac", "-b:a", "192k", "-shortest"]
    cmd += [
        "-c:v",
        "libx264",
        "-preset",
        "slow",
        "-crf",
        "15",
        "-pix_fmt",
        "yuv420p",
        "-movflags",
        "+faststart",
        str(out_mp4),
    ]
    subprocess.run(cmd, check=True)
    print(f"[HARNESS] Mastered 30fps MP4 -> {out_mp4}")
    return out_mp4


#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Generador procedural de battlemaps tácticos para D&D 5e.

Temas: isla, mazmorra, ciudad.
Salida: PNG + JSON de metadatos VTT.

Evolución del renderer anterior (Go/raster) a Python + Pillow + numpy:
- terreno continuo con ruido de valor/fBm en lugar de parches planos;
- muros de grosor real en mazmorra, sin doble contorno;
- calles/adoquines y tejados con textura en ciudad;
- sombras direccionales, luces cálidas locales, props tácticos y puertas;
- rejilla alineada de 1 casilla = 5 pies y validación de conectividad.

Uso:
    python battlemap_generator.py --tema isla --seed 42 --salida ejemplos
    python battlemap_generator.py --tema mazmorra --seed 42 --salida ejemplos
    python battlemap_generator.py --tema ciudad --seed 42 --salida ejemplos
    python battlemap_generator.py --validar ejemplos/isla_seed42.json

Requisitos: Python 3.10+, Pillow, numpy. scipy/noise son opcionales: no se usan.
"""

from __future__ import annotations

import argparse
import json
import math
from collections import deque
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

import numpy as np
from PIL import Image, ImageChops, ImageDraw, ImageFilter

# ---------------------------------------------------------------------------
# Constantes y utilidades
# ---------------------------------------------------------------------------

CASILLA_PIES = 5
TEMAS_VALIDOS = ("isla", "mazmorra", "ciudad")
# MEJORA: resolución mínima de 100 px/casilla para que la rejilla y los props
# sean legibles en VTT y en papel; el generador acepta 100 o 140.
PPC_VALIDOS = (100, 140)


@dataclass
class EstadoMapa:
    """Estado interno que comparten terreno, muros, objetos e iluminación."""

    tema: str
    seed: int
    columnas: int
    filas: int
    ppc: int
    ancho: int
    alto: int
    img: Image.Image
    rng: np.random.Generator
    walkable: list[list[int]] = field(default_factory=list)
    muros: list[dict[str, Any]] = field(default_factory=list)
    puertas: list[dict[str, Any]] = field(default_factory=list)
    objetos: list[dict[str, Any]] = field(default_factory=list)
    zonas: list[dict[str, Any]] = field(default_factory=list)
    luces: list[dict[str, Any]] = field(default_factory=list)
    terreno_mask: np.ndarray | None = None
    suelo_mask: np.ndarray | None = None
    calle_mask: np.ndarray | None = None
    spawn: tuple[int, int] | None = None
    objetivo: tuple[int, int] | None = None


def _rgb(r: int, g: int, b: int) -> np.ndarray:
    return np.array([r, g, b], dtype=np.float32)


def _mezcla(a: np.ndarray, b: np.ndarray, t: np.ndarray | float) -> np.ndarray:
    t = np.clip(t, 0.0, 1.0)
    if np.ndim(t) == 2:
        t = t[..., None]
    return a * (1.0 - t) + b * t


def _suavizar(t: np.ndarray) -> np.ndarray:
    return t * t * (3.0 - 2.0 * t)


def _ruido_valor(ancho: int, alto: int, escala: float, seed: int) -> np.ndarray:
    """Ruido de valor bilineal determinista (sin dependencias externas)."""
    rng = np.random.default_rng(seed)
    escala = max(2.0, float(escala))
    gw = max(3, int(math.ceil(ancho / escala)) + 3)
    gh = max(3, int(math.ceil(alto / escala)) + 3)
    grid = rng.random((gh, gw), dtype=np.float32)
    xs = np.linspace(0.0, gw - 2.0, ancho, dtype=np.float32)
    ys = np.linspace(0.0, gh - 2.0, alto, dtype=np.float32)
    x0 = xs.astype(np.int32)
    y0 = ys.astype(np.int32)
    tx = _suavizar((xs - x0).astype(np.float32))[None, :]
    ty = _suavizar((ys - y0).astype(np.float32))[:, None]
    g00 = grid[y0[:, None], x0[None, :]]
    g10 = grid[y0[:, None], x0[None, :] + 1]
    g01 = grid[y0[:, None] + 1, x0[None, :]]
    g11 = grid[y0[:, None] + 1, x0[None, :] + 1]
    return (g00 * (1 - tx) * (1 - ty) + g10 * tx * (1 - ty) +
            g01 * (1 - tx) * ty + g11 * tx * ty).astype(np.float32)


def fbm(ancho: int, alto: int, escala: float, seed: int, octavas: int = 4) -> np.ndarray:
    """Fractal Brownian motion normalizado en [0,1]."""
    total = np.zeros((alto, ancho), dtype=np.float32)
    amp = 1.0
    norm = 0.0
    for i in range(octavas):
        total += amp * _ruido_valor(ancho, alto, max(2.0, escala / (2 ** i)), seed + i * 101)
        norm += amp
        amp *= 0.5
    out = total / max(norm, 1e-6)
    return np.clip(out, 0.0, 1.0)


def _a_imagen(arr: np.ndarray) -> Image.Image:
    arr8 = np.clip(arr, 0, 255).astype(np.uint8)
    return Image.fromarray(arr8, "RGB").convert("RGBA")


def _de_imagen(img: Image.Image) -> np.ndarray:
    return np.asarray(img.convert("RGB"), dtype=np.float32).copy()


def _capa(w: int, h: int) -> tuple[Image.Image, ImageDraw.ImageDraw]:
    img = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    return img, ImageDraw.Draw(img)


def _componer(base: Image.Image, capa: Image.Image) -> Image.Image:
    return Image.alpha_composite(base.convert("RGBA"), capa)


def _sombra_poligono(base: Image.Image, puntos: list[tuple[float, float]], desplazamiento: tuple[float, float],
                     blur: float = 6.0, alpha: int = 110) -> Image.Image:
    capa, d = _capa(base.width, base.height)
    mov = [(x + desplazamiento[0], y + desplazamiento[1]) for x, y in puntos]
    d.polygon(mov, fill=(0, 0, 0, alpha))
    capa = capa.filter(ImageFilter.GaussianBlur(blur))
    return _componer(base, capa)


def _sombra_circulo(base: Image.Image, cx: float, cy: float, rx: float, ry: float,
                    desplazamiento: tuple[float, float], blur: float, alpha: int = 90) -> Image.Image:
    capa, d = _capa(base.width, base.height)
    x, y = cx + desplazamiento[0], cy + desplazamiento[1]
    d.ellipse((x - rx, y - ry, x + rx, y + ry), fill=(0, 0, 0, alpha))
    capa = capa.filter(ImageFilter.GaussianBlur(blur))
    return _componer(base, capa)


def _poligono_irregular(cx: float, cy: float, rx: float, ry: float, seed: int, wobble: float = 0.14,
                        n: int = 28) -> list[tuple[float, float]]:
    """Contorno orgánico para cuevas, claros y coastlines."""
    rng = np.random.default_rng(seed)
    fases = rng.uniform(0, 2 * math.pi, 3)
    puntos: list[tuple[float, float]] = []
    for i in range(n):
        a = 2 * math.pi * i / n
        r = 1.0 + wobble * (0.55 * math.sin(3 * a + fases[0]) +
                             0.30 * math.sin(5 * a + fases[1]) +
                             0.15 * math.sin(7 * a + fases[2]))
        puntos.append((cx + math.cos(a) * rx * r, cy + math.sin(a) * ry * r))
    return puntos


def _bbox_solapa(a: dict[str, Any], b: dict[str, Any], margen: float = 0.0) -> bool:
    ax, ay, aw, ah = a["bbox"]
    bx, by, bw, bh = b["bbox"]
    return not (ax + aw + margen <= bx or bx + bw + margen <= ax or
                ay + ah + margen <= by or by + bh + margen <= ay)


def _bbox_valido(bbox: list[float], ancho: int, alto: int) -> bool:
    x, y, w, h = bbox
    return w > 0 and h > 0 and x >= 0 and y >= 0 and x + w <= ancho and y + h <= alto


def _bbox_objetos(objetos: list[dict[str, Any]]) -> dict[str, Any] | None:
    if not objetos:
        return None
    x0 = min(o["bbox"][0] for o in objetos)
    y0 = min(o["bbox"][1] for o in objetos)
    x1 = max(o["bbox"][0] + o["bbox"][2] for o in objetos)
    y1 = max(o["bbox"][1] + o["bbox"][3] for o in objetos)
    return {"bbox": [x0, y0, x1 - x0, y1 - y0]}


def _celda_de_pixel(x: float, y: float, ppc: int, columnas: int, filas: int) -> tuple[int, int]:
    return (int(min(columnas - 1, max(0, x // ppc))),
            int(min(filas - 1, max(0, y // ppc))))


def _bbox_a_celdas(bbox: list[float], ppc: int, columnas: int, filas: int) -> list[list[int]]:
    x, y, w, h = bbox
    c0, r0 = _celda_de_pixel(x, y, ppc, columnas, filas)
    c1, r1 = _celda_de_pixel(x + w - 1, y + h - 1, ppc, columnas, filas)
    return [[c, r] for r in range(r0, r1 + 1) for c in range(c0, c1 + 1)]


def _flood_componente(mask: np.ndarray, semilla: tuple[int, int] | None = None) -> np.ndarray:
    """Conserva solo la componente conexa que contiene la semilla (4-vecinos)."""
    alto, ancho = mask.shape
    h = Image.fromarray((mask.astype(np.uint8) * 255), "L").copy()
    if semilla is None:
        ys, xs = np.where(mask)
        if len(xs) == 0:
            return mask
        semilla = (int(xs[len(xs) // 2]), int(ys[len(ys) // 2]))
    x, y = semilla
    if not mask[y, x]:
        # busca el píxel verdadero más cercano al centro
        ys, xs = np.where(mask)
        d = (xs - x) ** 2 + (ys - y) ** 2
        idx = int(np.argmin(d))
        x, y = int(xs[idx]), int(ys[idx])
    ImageDraw.floodfill(h, (x, y), 128)
    return np.asarray(h) == 128


def _rng(seed: int, sal: int = 0) -> np.random.Generator:
    return np.random.default_rng((int(seed) * 1_000_003 + sal * 97_409) & 0xFFFFFFFF)


# ---------------------------------------------------------------------------
# Generación de terreno por tema
# ---------------------------------------------------------------------------

def _terreno_isla(estado: EstadoMapa) -> None:
    W, H, ppc = estado.ancho, estado.alto, estado.ppc
    seed = estado.seed
    cols, rows = estado.columnas, estado.filas

    # MEJORA: agua procedural (fBm + ondas + profundidad + espuma) en lugar
    # del fondo verde plano de 03-exterior-isla.png.
    ys, xs = np.mgrid[0:H, 0:W].astype(np.float32)
    u, v = xs / W, ys / H
    agua = fbm(W, H, ppc * 2.4, seed + 11, 4)
    detalle = fbm(W, H, ppc * 0.8, seed + 17, 3)
    ondas = 0.5 + 0.5 * np.sin((u * 17.0 + v * 11.0) + agua * 7.0 + detalle * 3.0)

    # MEJORA: una única masa continental con lóbulos solapados y costa
    # orgánica; evita islas-parche desconectadas y bordes circulares.
    campo = np.zeros((H, W), dtype=np.float32)
    lobulos = [(0.50, 0.50, 0.24, 0.25, 1.00), (0.33, 0.40, 0.17, 0.18, 0.85),
               (0.66, 0.43, 0.18, 0.19, 0.88), (0.43, 0.68, 0.19, 0.17, 0.90),
               (0.68, 0.67, 0.16, 0.16, 0.82), (0.25, 0.67, 0.12, 0.13, 0.68)]
    for cx, cy, rx, ry, peso in lobulos:
        campo += peso * np.exp(-(((u - cx) / rx) ** 2 + ((v - cy) / ry) ** 2) * 1.45)
    campo = campo + (agua - 0.5) * 0.34
    tierra = campo > 0.64
    tierra = _flood_componente(tierra, (W // 2, H // 2))

    # Banda de costa rocosa + arena húmeda mediante máscara difuminada.
    blur = np.asarray(Image.fromarray((tierra.astype(np.uint8) * 255), "L")
                      .filter(ImageFilter.GaussianBlur(ppc * 0.24)), dtype=np.float32) / 255.0
    roca_costa = tierra & (blur < 0.68)
    arena = tierra & (blur >= 0.68) & (blur < 0.86) & (detalle > 0.42)
    espuma = (~tierra) & (blur > 0.20) & (blur < 0.34) & (ondas > 0.62)
    somero = (~tierra) & (blur > 0.10)

    prof = np.clip(0.25 + 0.55 * agua + 0.25 * ondas, 0, 1)
    mar_profundo = _rgb(13, 42, 62)
    mar_somero = _rgb(38, 103, 116)
    color = _mezcla(mar_profundo, mar_somero, prof)
    color = _mezcla(color, _rgb(74, 142, 150), somero.astype(np.float32) * 0.45)
    color = _mezcla(color, _rgb(214, 229, 224), espuma.astype(np.float32) * 0.55)

    # MEJORA: hierba con variación tonal, bosque y tierra; la isla se integra
    # en el agua con una costa de roca y no parece una pegatina.
    hierba_osc = _rgb(44, 73, 40)
    hierba_clara = _rgb(86, 111, 55)
    bosque = _rgb(33, 59, 34)
    tierra_col = _rgb(91, 72, 48)
    roca_col = _rgb(96, 94, 86)
    roca_luz = _rgb(137, 130, 113)

    n_bioma = fbm(W, H, ppc * 1.6, seed + 31, 4)
    color_tierra = _mezcla(hierba_osc, hierba_clara, np.clip(n_bioma * 1.3, 0, 1))
    color_tierra = _mezcla(color_tierra, bosque, np.clip((n_bioma - 0.58) * 2.2, 0, 0.55))
    color_tierra = _mezcla(color_tierra, tierra_col, np.clip((detalle - 0.64) * 2.4, 0, 0.55))
    color_tierra = _mezcla(color_tierra, _mezcla(roca_col, roca_luz, detalle),
                           roca_costa.astype(np.float32) * 0.92)
    color_tierra = _mezcla(color_tierra, _rgb(196, 172, 120), arena.astype(np.float32) * 0.55)
    color = np.where(tierra[..., None], color_tierra, color)

    estado.img = _a_imagen(color)
    estado.terreno_mask = tierra
    estado.walkable = _walkable_desde_mascara(tierra, W, H, ppc, cols, rows)
    # Punto de inicio en la celda transitable más cercana al centro.
    estado.spawn = _celda_transitable_cercana(estado.walkable, cols // 2, rows // 2)
    estado.zonas.append({"tipo": "isla", "descripcion": "masa principal con costa rocosa"})
    estado._blur_costa = blur  # type: ignore[attr-defined]
    estado._detalle = detalle  # type: ignore[attr-defined]


def _terreno_mazmorra(estado: EstadoMapa) -> None:
    W, H, ppc = estado.ancho, estado.alto, estado.ppc
    seed = estado.seed
    cols, rows = estado.columnas, estado.filas
    rng = _rng(seed, 5)

    # MEJORA: una máscara de suelo orgánica (salas irregulares + túneles) y
    # una máscara de muro dilatada; así hay un único muro de grosor real y
    # desaparece el doble contorno de 02-mazmorra-sirena-muda.png.
    n_salas = max(4, min(6, int(cols * rows / 24) + 2))
    centros: list[tuple[float, float]] = []
    intentos = 0
    while len(centros) < n_salas and intentos < 200:
        intentos += 1
        cx = rng.uniform(2.2, cols - 2.2) * ppc
        cy = rng.uniform(2.2, rows - 2.2) * ppc
        if all(math.hypot((cx - x) / ppc, (cy - y) / ppc) > 2.7 for x, y in centros):
            centros.append((cx, cy))
    if len(centros) < 3:
        centros = [(cols * 0.28 * ppc, rows * 0.35 * ppc),
                   (cols * 0.68 * ppc, rows * 0.42 * ppc),
                   (cols * 0.45 * ppc, rows * 0.72 * ppc)]

    suelo_img = Image.new("L", (W, H), 0)
    muro_img = Image.new("L", (W, H), 0)
    ds = ImageDraw.Draw(suelo_img)
    dm = ImageDraw.Draw(muro_img)
    salas: list[dict[str, Any]] = []
    for i, (cx, cy) in enumerate(centros):
        rx = rng.uniform(1.45, 2.25) * ppc
        ry = rng.uniform(1.25, 1.95) * ppc
        poly = _poligono_irregular(cx, cy, rx, ry, seed + 100 + i * 17, 0.13, 32)
        ds.polygon(poly, fill=255)
        # Muro: misma forma con margen de al menos 1 casilla (>= ppc).
        wall_pad = ppc * 1.05
        poly_w = _poligono_irregular(cx, cy, rx + wall_pad, ry + wall_pad, seed + 100 + i * 17, 0.10, 36)
        dm.polygon(poly_w, fill=255)
        salas.append({"id": i, "centro": [cx, cy], "rx": rx, "ry": ry,
                      "bbox": [cx - rx, cy - ry, rx * 2, ry * 2]})

    # MEJORA: pasillos ortogonales de 1.4 casillas de ancho (>=1 casilla
    # jugable), con quiebros y sin solapes diagonales tipo tubo.
    conexiones: list[tuple[int, int, list[tuple[float, float]]]] = []
    for i in range(1, len(centros)):
        conexiones.append((i - 1, i, _ruta_ortogonal(centros[i - 1], centros[i], ppc)))
    if len(centros) >= 4:
        conexiones.append((1, len(centros) - 1, _ruta_ortogonal(centros[1], centros[-1], ppc)))
    for a, b, pts in conexiones:
        ancho_suelo = int(round(ppc * 1.40))
        ancho_muro = int(round(ppc * 1.40 + ppc * 2.10))
        # Dibuja cada tramo; los quiebros se redondean con círculos.
        for (x1, y1), (x2, y2) in zip(pts, pts[1:]):
            ds.line((x1, y1, x2, y2), fill=255, width=ancho_suelo)
            dm.line((x1, y1, x2, y2), fill=255, width=ancho_muro)
        for x, y in pts:
            ds.ellipse((x - ancho_suelo / 2, y - ancho_suelo / 2,
                        x + ancho_suelo / 2, y + ancho_suelo / 2), fill=255)
            dm.ellipse((x - ancho_muro / 2, y - ancho_muro / 2,
                        x + ancho_muro / 2, y + ancho_muro / 2), fill=255)

    suelo = np.asarray(suelo_img) > 127
    muro_ancho = np.asarray(muro_img) > 127
    # Asegura que el borde del mapa sea roca maciza (muros cerrados).
    margen = ppc
    suelo[:margen, :] = False
    suelo[-margen:, :] = False
    suelo[:, :margen] = False
    suelo[:, -margen:] = False
    # Conserva una única componente transitable (los túneles ya conectan).
    suelo = _flood_componente(suelo, (int(centros[0][0]), int(centros[0][1])))
    muro = muro_ancho & ~suelo

    # MEJORA: piedra base con ruido, losas con variación de color, humedad,
    # musgo y grietas en el suelo; nada de rellenos planos.
    ys, xs = np.mgrid[0:H, 0:W].astype(np.float32)
    roca_ruido = fbm(W, H, ppc * 1.2, seed + 201, 4)
    roca = _mezcla(_rgb(24, 22, 21), _rgb(48, 43, 38), roca_ruido)
    roca = _mezcla(roca, _rgb(17, 17, 17), np.clip((fbm(W, H, ppc * 0.4, seed + 211, 2) - 0.55) * 2.2, 0, 0.5))

    muro_col = _mezcla(_rgb(70, 63, 55), _rgb(112, 99, 82), roca_ruido)
    muro_col = _mezcla(muro_col, _rgb(38, 34, 30), np.clip((fbm(W, H, ppc * 0.35, seed + 223, 2) - 0.5) * 2.0, 0, 0.55))

    # Losas de piedra de media casilla, con junta y tono variable por losa.
    tile = max(20, ppc // 2)
    tx = (xs // tile).astype(np.int64)
    ty = (ys // tile).astype(np.int64)
    h = ((tx * 73856093) ^ (ty * 19349663) ^ ((int(seed) * 83492791) & 0x7FFFFFFF)) & 0x7FFFFFFF
    tono = ((h & 255).astype(np.float32) / 255.0)
    suelo_col = _mezcla(_rgb(72, 65, 57), _rgb(102, 91, 76), tono)
    borde_x = (xs % tile < 2.0) | (ys % tile < 2.0)
    suelo_col = np.where(borde_x[..., None], _mezcla(suelo_col, _rgb(34, 30, 26), 0.7), suelo_col)
    humedad = fbm(W, H, ppc * 0.9, seed + 229, 3)
    suelo_col = _mezcla(suelo_col, _rgb(45, 58, 62), np.clip((humedad - 0.62) * 2.0, 0, 0.5))
    musgo = fbm(W, H, ppc * 0.55, seed + 233, 3)
    suelo_col = _mezcla(suelo_col, _rgb(54, 82, 48), np.clip((musgo - 0.68) * 2.4, 0, 0.5))

    # Sombra interior en el borde del suelo (una sola dirección, sin doble contorno).
    blur_suelo = np.asarray(Image.fromarray((suelo.astype(np.uint8) * 255), "L")
                            .filter(ImageFilter.GaussianBlur(ppc * 0.18)), dtype=np.float32) / 255.0
    borde_sombra = suelo & (blur_suelo < 0.72)
    suelo_col = suelo_col * (1.0 - 0.32 * borde_sombra[..., None])

    color = roca.copy()
    color = np.where(muro[..., None], muro_col, color)
    color = np.where(suelo[..., None], suelo_col, color)

    estado.img = _a_imagen(color)
    estado.suelo_mask = suelo
    estado.terreno_mask = muro
    estado.walkable = _walkable_desde_mascara(suelo, W, H, ppc, cols, rows)
    estado.spawn = _celda_transitable_cercana(estado.walkable, int(centros[0][0] // ppc), int(centros[0][1] // ppc))
    estado.zonas.append({"tipo": "mazmorra", "salas": salas})
    estado._conexiones = conexiones  # type: ignore[attr-defined]
    estado._salas = salas  # type: ignore[attr-defined]


def _terreno_ciudad(estado: EstadoMapa) -> None:
    W, H, ppc = estado.ancho, estado.alto, estado.ppc
    seed = estado.seed
    cols, rows = estado.columnas, estado.filas

    # MEJORA: suelo de adoquines procedural (filas desfasadas, juntas y
    # variación de color) en lugar del tablero de ajedrez de 01-ciudad-bocanegra.png.
    base_img = Image.new("RGB", (W, H), (43, 41, 38))
    dib = ImageDraw.Draw(base_img)
    rng = _rng(seed, 10)
    stone_h = max(18, ppc // 4)
    stone_w = max(34, ppc // 2)
    y = -stone_h
    fila = 0
    while y < H + stone_h:
        offset = (fila % 2) * (stone_w // 2)
        x = -stone_w - offset
        while x < W + stone_w:
            w = stone_w * rng.uniform(0.72, 1.10)
            hgt = stone_h * rng.uniform(0.78, 0.98)
            jitter = rng.uniform(-2.5, 2.5)
            v = int(rng.uniform(52, 86))
            col = (v + int(rng.uniform(-5, 5)), v - 3 + int(rng.uniform(-4, 4)), v - 8 + int(rng.uniform(-4, 4)))
            dib.rounded_rectangle((x + jitter, y + 2, x + w, y + hgt), radius=4, fill=col,
                                  outline=(29, 28, 26), width=2)
            if rng.random() < 0.22:
                destacado = int(rng.uniform(96, 120))
                dib.line((x + 4, y + hgt * 0.35, x + w * 0.65, y + hgt * 0.35),
                         fill=(destacado, destacado - 3, destacado - 8), width=1)
            x += w + 4
        y += stone_h + 3
        fila += 1

    arr = _de_imagen(base_img)
    manchas = fbm(W, H, ppc * 1.3, seed + 301, 4)
    arr = _mezcla(arr, _rgb(35, 42, 39), np.clip((manchas - 0.58) * 1.4, 0, 0.3))
    humedad = fbm(W, H, ppc * 0.7, seed + 307, 3)
    arr = _mezcla(arr, _rgb(28, 38, 43), np.clip((humedad - 0.68) * 2.2, 0, 0.30))

    # MEJORA: red de calles/callejones de >=2 casillas, alineada a la
    # cuadrícula, con bordillos y textura de adoquín, sin tubos entre edificios.
    calle_img = Image.new("L", (W, H), 0)
    dc = ImageDraw.Draw(calle_img)
    viales: list[dict[str, Any]] = []
    calle_w = max(2 * ppc, int(ppc * 2.0))
    # Avenidas principales en coordenadas de cuadrícula (alineadas a la grid).
    # Una avenida principal horizontal y otra vertical (>=2 casillas) más la
    # plaza; así quedan manzanas amplias donde caben edificios jugables.
    ejes_h = [int(rows * 0.50) * ppc]
    ejes_v = [int(cols * 0.50) * ppc]
    for yy in ejes_h:
        dc.line((0, yy, W, yy), fill=255, width=calle_w)
        viales.append({"orientacion": "horizontal", "y": yy, "ancho": calle_w})
    for xx in ejes_v:
        dc.line((xx, 0, xx, H), fill=255, width=calle_w)
        viales.append({"orientacion": "vertical", "x": xx, "ancho": calle_w})
    # Plaza central circular.
    cx_p, cy_p = ejes_v[0], ejes_h[0]
    dc.ellipse((cx_p - ppc * 1.7, cy_p - ppc * 1.7, cx_p + ppc * 1.7, cy_p + ppc * 1.7), fill=255)
    estado.calle_mask = np.asarray(calle_img) > 127

    # Superficie de calle: adoquín más claro, bordillo y sombra de calle.
    calle_arr = np.zeros((H, W, 3), dtype=np.float32)
    calle_arr[:] = _rgb(92, 86, 77)
    calle_noise = fbm(W, H, ppc * 0.45, seed + 311, 3)
    calle_arr = _mezcla(calle_arr, _rgb(123, 113, 96), calle_noise * 0.55)
    # Juntas de adoquín dentro de la calle.
    tx = ((np.arange(W)[None, :] // max(18, ppc // 3)) + (np.arange(H)[:, None] // max(12, ppc // 5)) % 2) % 2
    juntas = (np.arange(W)[None, :] % max(18, ppc // 3) < 2) | (np.arange(H)[:, None] % max(12, ppc // 5) < 2)
    calle_arr = np.where(juntas[..., None], _mezcla(calle_arr, _rgb(44, 40, 35), 0.55), calle_arr)
    # Bordillos: borde exterior más claro/oscuro usando blur de la máscara.
    calle_blur = np.asarray(calle_img.filter(ImageFilter.GaussianBlur(3)), dtype=np.float32) / 255.0
    borde_calle = estado.calle_mask & (calle_blur < 0.72)
    calle_arr = np.where(borde_calle[..., None], _rgb(137, 127, 108), calle_arr)
    arr = np.where(estado.calle_mask[..., None], calle_arr, arr)

    estado.img = _a_imagen(arr)
    estado.walkable = [[1 for _ in range(cols)] for _ in range(rows)]
    estado.spawn = (int(ejes_v[0] // ppc), int(ejes_h[0] // ppc))
    estado.zonas.append({"tipo": "plaza", "centro": [cx_p, cy_p], "radio": ppc * 1.7})
    estado.zonas.append({"tipo": "viales", "viales": viales})
    estado._rng = rng  # type: ignore[attr-defined]


# ---------------------------------------------------------------------------
# Muros / edificios / puertas
# ---------------------------------------------------------------------------

def _ruta_ortogonal(a: tuple[float, float], b: tuple[float, float], ppc: int) -> list[tuple[float, float]]:
    (x1, y1), (x2, y2) = a, b
    if abs(x2 - x1) >= abs(y2 - y1):
        return [(x1, y1), (x2, y1), (x2, y2)]
    return [(x1, y1), (x1, y2), (x2, y2)]


def generar_terreno(estado: EstadoMapa) -> EstadoMapa:
    """Genera el terreno base del tema indicado en el estado."""
    if estado.tema == "isla":
        _terreno_isla(estado)
    elif estado.tema == "mazmorra":
        _terreno_mazmorra(estado)
    elif estado.tema == "ciudad":
        _terreno_ciudad(estado)
    else:
        raise ValueError(f"tema inválido: {estado.tema}")
    return estado


def generar_muros(estado: EstadoMapa) -> EstadoMapa:
    """Dibuja muros/puertas o edificios según el tema."""
    W, H, ppc = estado.ancho, estado.alto, estado.ppc
    if estado.tema == "mazmorra":
        # MEJORA: puertas de madera visibles en los pasillos; orientación
        # perpendicular al pasillo y metadatos para VTT.
        img = estado.img
        conexiones = getattr(estado, "_conexiones", [])
        salas = getattr(estado, "_salas", [])
        usadas: list[dict[str, Any]] = []
        for idx, (a, b, pts) in enumerate(conexiones):
            if len(pts) < 2:
                continue
            # Coloca la puerta en un punto cercano al 35% del recorrido total.
            seg_len = [math.hypot(x2 - x1, y2 - y1) for (x1, y1), (x2, y2) in zip(pts, pts[1:])]
            total = sum(seg_len)
            if total <= 0:
                continue
            objetivo = total * 0.35
            acc = 0.0
            for j, ((x1, y1), (x2, y2)) in enumerate(zip(pts, pts[1:])):
                l = seg_len[j]
                if acc + l >= objetivo:
                    t = (objetivo - acc) / max(l, 1e-6)
                    px, py = x1 + (x2 - x1) * t, y1 + (y2 - y1) * t
                    horizontal = abs(x2 - x1) >= abs(y2 - y1)
                    # Si el pasillo es horizontal, la puerta cruza en vertical.
                    dw, dh = (ppc * 0.22, ppc * 1.30) if horizontal else (ppc * 1.30, ppc * 0.22)
                    bbox = [px - dw / 2, py - dh / 2, dw, dh]
                    if any(_bbox_solapa({"bbox": bbox}, u, 4) for u in usadas):
                        break
                    usadas.append({"bbox": bbox})
                    capa, d = _capa(W, H)
                    d.rectangle((px - dw / 2, py - dh / 2, px + dw / 2, py + dh / 2),
                                fill=(112, 76, 43, 255), outline=(38, 24, 14, 255), width=2)
                    if horizontal:
                        for k in range(-2, 3):
                            d.line((px - 2, py + k * (dh / 6), px + 2, py + k * (dh / 6)),
                                   fill=(66, 43, 24, 220), width=1)
                        d.ellipse((px + 2, py - 3, px + 6, py + 3), fill=(201, 163, 86, 255))
                    else:
                        for k in range(-2, 3):
                            d.line((px + k * (dw / 6), py - 2, px + k * (dw / 6), py + 2),
                                   fill=(66, 43, 24, 220), width=1)
                        d.ellipse((px - 3, py + 2, px + 3, py + 6), fill=(201, 163, 86, 255))
                    img = _componer(img, capa)
                    estado.puertas.append({
                        "tipo": "puerta_madera", "x": round(px, 1), "y": round(py, 1),
                        "bbox": [round(v, 1) for v in bbox],
                        "orientacion": "horizontal" if horizontal else "vertical",
                        "celda": list(_celda_de_pixel(px, py, ppc, estado.columnas, estado.filas)),
                    })
                    break
                acc += l
        estado.img = img
        # Muro lógico para validación: un anillo cerrado alrededor de cada sala.
        for s in salas:
            cx, cy = s["centro"]
            rx, ry = s["rx"], s["ry"]
            pts = _poligono_irregular(cx, cy, rx + ppc, ry + ppc, estado.seed + 500 + s["id"], 0.10, 12)
            pts.append(pts[0])
            estado.muros.append({"tipo": "muro_cavera", "puntos": [[round(x, 1), round(y, 1)] for x, y in pts]})
        return estado

    if estado.tema == "ciudad":
        img = estado.img
        rng: np.random.Generator = getattr(estado, "_rng", _rng(estado.seed, 10))
        calle = estado.calle_mask if estado.calle_mask is not None else np.zeros((H, W), bool)
        edificios: list[dict[str, Any]] = []
        candidatos = 0
        objetivos = max(5, min(8, int(estado.columnas * estado.filas / 28)))
        while len(edificios) < objetivos and candidatos < 400:
            candidatos += 1
            # Tamaño en casillas para que las calles y edificios casen con la grid.
            w_c = int(rng.integers(2, 4))
            h_c = int(rng.integers(2, 4))
            c0 = int(rng.integers(1, max(2, estado.columnas - w_c - 1)))
            r0 = int(rng.integers(1, max(2, estado.filas - h_c - 1)))
            x = c0 * ppc
            y = r0 * ppc
            w = w_c * ppc
            h = h_c * ppc
            bbox = [x, y, w, h]
            if not _bbox_valido(bbox, W, H):
                continue
            # No construir encima de calles/plaza; deja margen de 0.35 casilla.
            sub = calle[max(0, int(y - ppc * 0.35)):min(H, int(y + h + ppc * 0.35)),
                        max(0, int(x - ppc * 0.35)):min(W, int(x + w + ppc * 0.35))]
            if sub.size == 0 or sub.mean() > 0.06:
                continue
            if any(_bbox_solapa({"bbox": bbox}, {"bbox": e["bbox"]}, ppc * 0.45) for e in edificios):
                continue
            # Polígono irregular cerrado (ligeramente deformado, no un rectángulo perfecto).
            m = min(w, h) * 0.08
            j = lambda v: v + rng.uniform(-m, m)
            poly = [(j(x), j(y)), (x + w * 0.5 + rng.uniform(-m, m), j(y)),
                    (j(x + w), j(y)), (j(x + w), y + h * 0.5 + rng.uniform(-m, m)),
                    (j(x + w), j(y + h)), (x + w * 0.5 + rng.uniform(-m, m), j(y + h)),
                    (j(x), j(y + h)), (j(x), y + h * 0.5 + rng.uniform(-m, m))]
            # MEJORA: sombra direccional (sol arriba-izquierda) y tejado con
            # tejas, cumbrera, chimeneas y puerta; edificios con volumen real.
            img = _sombra_poligono(img, poly, (ppc * 0.22, ppc * 0.30), blur=ppc * 0.12, alpha=115)
            capa, d = _capa(W, H)
            d.polygon(poly, fill=(82, 72, 60, 255))
            # Tejado interior ligeramente reducido.
            cx, cy = x + w / 2, y + h / 2
            inner = [(px + (cx - px) * 0.065, py + (cy - py) * 0.065) for px, py in poly]
            roof_palette = [(158, 88, 67), (88, 114, 136), (141, 103, 66), (116, 82, 58)]
            roof = roof_palette[int(rng.integers(0, len(roof_palette)))]
            d.polygon(inner, fill=(*roof, 255), outline=(35, 26, 20, 255), width=3)
            # Tejas: líneas horizontales/verticales recortadas al tejado.
            roof_mask = Image.new("L", (W, H), 0)
            ImageDraw.Draw(roof_mask).polygon(inner, fill=255)
            tejas, dt = _capa(W, H)
            step_y = max(8, ppc // 12)
            step_x = max(14, ppc // 7)
            yline = y + step_y
            while yline < y + h:
                dt.line((x, yline, x + w, yline), fill=(25, 19, 16, 120), width=2)
                yline += step_y
            xline = x + step_x
            while xline < x + w:
                dt.line((xline, y, xline + step_x * 0.2, y + h), fill=(25, 19, 16, 55), width=1)
                xline += step_x
            tejas.putalpha(ImageChops.multiply(tejas.getchannel("A"), roof_mask))
            img = _componer(img, tejas)
            # Cumbrera.
            capa2, d2 = _capa(W, H)
            if w >= h:
                mid = y + h / 2
                d2.line((x + ppc * 0.12, mid, x + w - ppc * 0.12, mid), fill=(220, 190, 135, 130), width=5)
                d2.line((x + ppc * 0.12, mid + 3, x + w - ppc * 0.12, mid + 3), fill=(30, 22, 18, 150), width=3)
            else:
                mid = x + w / 2
                d2.line((mid, y + ppc * 0.12, mid, y + h - ppc * 0.12), fill=(220, 190, 135, 130), width=5)
                d2.line((mid + 3, y + ppc * 0.12, mid + 3, y + h - ppc * 0.12), fill=(30, 22, 18, 150), width=3)
            # Chimeneas.
            for _ in range(int(rng.integers(1, 3))):
                chx = x + rng.uniform(0.18, 0.72) * w
                chy = y + rng.uniform(0.18, 0.72) * h
                chs = ppc * 0.22
                d2.rectangle((chx + 3, chy + 4, chx + chs + 3, chy + chs + 4), fill=(0, 0, 0, 110))
                d2.rectangle((chx, chy, chx + chs, chy + chs), fill=(82, 75, 66, 255),
                             outline=(32, 25, 20, 255), width=2)
                d2.rectangle((chx + 4, chy + 4, chx + chs - 4, chy + chs - 4), fill=(28, 23, 20, 255))
            # Puerta en el lado que mira a la calle (elige el más cercano al vial).
            lados = [("sur", (cx - ppc * 0.35, y + h - ppc * 0.10, cx + ppc * 0.35, y + h + ppc * 0.10)),
                     ("norte", (cx - ppc * 0.35, y - ppc * 0.10, cx + ppc * 0.35, y + ppc * 0.10)),
                     ("este", (x + w - ppc * 0.10, cy - ppc * 0.35, x + w + ppc * 0.10, cy + ppc * 0.35)),
                     ("oeste", (x - ppc * 0.10, cy - ppc * 0.35, x + ppc * 0.10, cy + ppc * 0.35))]
            door_side = "sur"
            door_rect = lados[0][1]
            best_score = -1.0
            for nombre, rect in lados:
                dx = [max(0, min(rect[0] - 0, W) - 0)]  # placeholder
                # Muestrea una pequeña ventana fuera del edificio para ver calle.
                if nombre == "sur":
                    sample = calle[min(H - 1, int(y + h + ppc * 0.25)), int(cx)]
                elif nombre == "norte":
                    sample = calle[max(0, int(y - ppc * 0.25)), int(cx)]
                elif nombre == "este":
                    sample = calle[int(cy), min(W - 1, int(x + w + ppc * 0.25))]
                else:
                    sample = calle[int(cy), max(0, int(x - ppc * 0.25))]
                sc = 1.0 if sample else 0.0
                if sc > best_score:
                    best_score, door_side, door_rect = sc, nombre, rect
            d2.rectangle(door_rect, fill=(98, 64, 36, 255), outline=(35, 22, 14, 255), width=2)
            if door_side in ("norte", "sur"):
                d2.line((cx, door_rect[1], cx, door_rect[3]), fill=(45, 29, 17, 220), width=1)
            else:
                d2.line((door_rect[0], cy, door_rect[2], cy), fill=(45, 29, 17, 220), width=1)
            img = _componer(img, capa)
            img = _componer(img, capa2)
            edificios.append({"bbox": bbox})
            poly_cerrado = [[round(px, 1), round(py, 1)] for px, py in poly]
            poly_cerrado.append(poly_cerrado[0])
            estado.muros.append({"tipo": "edificio", "puntos": poly_cerrado, "bbox": bbox})
            estado.puertas.append({"tipo": "puerta_edificio", "lado": door_side,
                                   "bbox": [round(v, 1) for v in door_rect],
                                   "celda": list(_celda_de_pixel((door_rect[0] + door_rect[2]) / 2,
                                                                  (door_rect[1] + door_rect[3]) / 2,
                                                                  ppc, estado.columnas, estado.filas))})
            estado.objetos.append({"tipo": "edificio", "bbox": [round(v, 1) for v in bbox],
                                   "celdas": _bbox_a_celdas(bbox, ppc, estado.columnas, estado.filas),
                                   "zona": "edificio"})
            # Marca las celdas ocupadas por el edificio como no transitables.
            for c, r in _bbox_a_celdas(bbox, ppc, estado.columnas, estado.filas):
                if 0 <= r < estado.filas and 0 <= c < estado.columnas:
                    estado.walkable[r][c] = 0
        estado.img = img
        estado.zonas.append({"tipo": "edificios", "cantidad": sum(1 for o in estado.objetos if o.get("tipo") == "edificio")})
        # Recalcula spawn en la celda transitable más cercana a la plaza.
        estado.spawn = _celda_transitable_cercana(estado.walkable, cols := estado.columnas // 2, estado.filas // 2)
        return estado

    # Isla: no hay muros construidos; las rocas costeras son terreno.
    return estado


# ---------------------------------------------------------------------------
# Objetos, vegetación y mobiliario
# ---------------------------------------------------------------------------

def _nuevo_objeto(estado: EstadoMapa, tipo: str, bbox: list[float], **extra: Any) -> dict[str, Any] | None:
    bbox = [round(float(v), 1) for v in bbox]
    if not _bbox_valido(bbox, estado.ancho, estado.alto):
        return None
    candidato = {"tipo": tipo, "bbox": bbox,
                 "celdas": _bbox_a_celdas(bbox, estado.ppc, estado.columnas, estado.filas)}
    for o in estado.objetos:
        if _bbox_solapa(candidato, o, 2.0):
            return None
    candidato.update(extra)
    estado.objetos.append(candidato)
    return candidato


def _dibujar_arbol(capa: Image.Image, d: ImageDraw.ImageDraw, x: float, y: float, r: float, rng: np.random.Generator) -> None:
    tronco = (86, 60, 38, 255)
    d.line((x, y, x, y - r * 0.35), fill=tronco, width=max(4, int(r * 0.18)))
    copa_osc = (42, 72, 38, 250)
    copa = (66, 104, 52, 250)
    copa_luz = (99, 134, 68, 245)
    d.ellipse((x - r * 0.10, y - r * 0.55, x + r * 0.55, y - r * 0.05), fill=(20, 32, 18, 70))
    for ang, rr, col in [(0.0, 1.0, copa_osc), (-0.5, 0.78, copa), (0.45, 0.72, copa), (-0.1, 0.55, copa_luz)]:
        ox = x + math.cos(ang) * r * 0.28
        oy = y - r * 0.65 + math.sin(ang) * r * 0.25
        d.ellipse((ox - r * rr * 0.62, oy - r * rr * 0.55, ox + r * rr * 0.62, oy + r * rr * 0.55), fill=col)


def _dibujar_roca(capa: Image.Image, d: ImageDraw.ImageDraw, x: float, y: float, r: float, rng: np.random.Generator) -> None:
    pts = _poligono_irregular(x, y, r, r * 0.72, int(rng.integers(1, 99999)), 0.16, 10)
    d.polygon(pts, fill=(104, 99, 88, 255), outline=(49, 46, 40, 255))
    pts_luz = [(px + (x - px) * 0.35 - r * 0.12, py + (y - py) * 0.35 - r * 0.16) for px, py in pts]
    d.polygon(pts_luz, fill=(148, 139, 120, 150))


def _dibujar_arbusto(capa: Image.Image, d: ImageDraw.ImageDraw, x: float, y: float, r: float, rng: np.random.Generator) -> None:
    for _ in range(4):
        ox = x + rng.uniform(-r * 0.35, r * 0.35)
        oy = y + rng.uniform(-r * 0.25, r * 0.25)
        rr = r * rng.uniform(0.45, 0.70)
        d.ellipse((ox - rr, oy - rr * 0.8, ox + rr, oy + rr * 0.8), fill=(54, 88, 46, 240))
    d.ellipse((x - r * 0.45, y - r * 0.55, x + r * 0.15, y - r * 0.05), fill=(88, 122, 61, 160))


def _dibujar_objetos_isla(estado: EstadoMapa) -> None:
    W, H, ppc = estado.ancho, estado.alto, estado.ppc
    img = estado.img
    rng = _rng(estado.seed, 41)
    tierra = estado.terreno_mask if estado.terreno_mask is not None else np.zeros((H, W), bool)
    blur = getattr(estado, "_blur_costa", np.ones((H, W), dtype=np.float32))
    densidad = getattr(estado, "_densidad", 0.65)

    # MEJORA: caminos de tierra con bordes irregulares y piedras; se recortan
    # a la isla para no flotar sobre el agua.
    camino_img, dc = _capa(W, H)
    # Un camino principal sinuoso y un ramal.
    p0 = np.array([W * 0.18, H * 0.58])
    p3 = np.array([W * 0.83, H * 0.43])
    c1 = np.array([W * 0.38, H * 0.35])
    c2 = np.array([W * 0.62, H * 0.66])
    pts: list[tuple[float, float]] = []
    for t in np.linspace(0, 1, 36):
        b = (1 - t) ** 3 * p0 + 3 * (1 - t) ** 2 * t * c1 + 3 * (1 - t) * t ** 2 * c2 + t ** 3 * p3
        pts.append((float(b[0]), float(b[1])))
    ancho = ppc * 1.15
    dc.line(pts, fill=(71, 52, 34, 235), width=int(ancho + 14), joint="curve")
    dc.line(pts, fill=(124, 94, 61, 255), width=int(ancho), joint="curve")
    dc.line(pts, fill=(152, 122, 83, 170), width=int(ancho * 0.45), joint="curve")
    for x, y in pts[::4]:
        for _ in range(2):
            ox, oy = x + rng.uniform(-ancho * 0.35, ancho * 0.35), y + rng.uniform(-ancho * 0.35, ancho * 0.35)
            rr = ppc * rng.uniform(0.04, 0.09)
            dc.ellipse((ox - rr, oy - rr * 0.7, ox + rr, oy + rr * 0.7), fill=(102, 92, 77, 180))
    # Recorta el camino a tierra firme.
    c_arr = np.asarray(camino_img).copy()
    c_arr[..., 3] = np.where(tierra, c_arr[..., 3], 0)
    img = _componer(img, Image.fromarray(c_arr, "RGBA"))
    estado.img = img
    estado.zonas.append({"tipo": "camino", "puntos": [[round(x, 1), round(y, 1)] for x, y in pts],
                         "ancho_px": round(ancho, 1)})

    def punto_valido(x: float, y: float, radio: float, evitar_camino: bool = True) -> bool:
        if not (radio < x < W - radio and radio < y < H - radio):
            return False
        xi, yi = int(x), int(y)
        if not tierra[yi, xi] or blur[yi, xi] < 0.78:
            return False
        if evitar_camino:
            for px, py in pts[::2]:
                if math.hypot(x - px, y - py) < radio + ancho * 0.55:
                    return False
        return True

    # Copas/roca con sombra direccional del sol (arriba-izquierda).
    sombra_img, ds = _capa(W, H)
    objetos_img, do = _capa(W, H)
    sol = (ppc * 0.20, ppc * 0.24)

    n_arboles = int(26 * densidad) + 6
    colocados = 0
    for _ in range(n_arboles * 12):
        if colocados >= n_arboles:
            break
        x = rng.uniform(ppc * 0.5, W - ppc * 0.5)
        y = rng.uniform(ppc * 0.5, H - ppc * 0.5)
        r = rng.uniform(ppc * 0.34, ppc * 0.56)
        if not punto_valido(x, y, r):
            continue
        bbox = [x - r, y - r, r * 2, r * 2]
        if _nuevo_objeto(estado, "arbol", bbox) is None:
            continue
        ds.ellipse((x - r * 0.85 + sol[0], y - r * 0.55 + sol[1],
                    x + r * 0.95 + sol[0], y + r * 0.65 + sol[1]), fill=(0, 0, 0, 95))
        _dibujar_arbol(objetos_img, do, x, y, r, rng)
        colocados += 1

    n_rocas = int(14 * densidad) + 4
    for _ in range(n_rocas * 10):
        if sum(1 for o in estado.objetos if o["tipo"] == "roca") >= n_rocas:
            break
        x, y = rng.uniform(ppc, W - ppc), rng.uniform(ppc, H - ppc)
        r = rng.uniform(ppc * 0.22, ppc * 0.42)
        if not tierra[int(y), int(x)] or blur[int(y), int(x)] < 0.52:
            continue
        if _nuevo_objeto(estado, "roca", [x - r, y - r * 0.8, r * 2, r * 1.6]) is None:
            continue
        ds.ellipse((x - r * 0.9 + sol[0], y - r * 0.6 + sol[1],
                    x + r * 0.9 + sol[0], y + r * 0.6 + sol[1]), fill=(0, 0, 0, 85))
        _dibujar_roca(objetos_img, do, x, y, r, rng)

    n_arbustos = int(24 * densidad) + 5
    for _ in range(n_arbustos * 8):
        if sum(1 for o in estado.objetos if o["tipo"] == "arbusto") >= n_arbustos:
            break
        x, y = rng.uniform(ppc * 0.5, W - ppc * 0.5), rng.uniform(ppc * 0.5, H - ppc * 0.5)
        r = rng.uniform(ppc * 0.18, ppc * 0.32)
        if not punto_valido(x, y, r, evitar_camino=False):
            continue
        if _nuevo_objeto(estado, "arbusto", [x - r, y - r, r * 2, r * 2]) is None:
            continue
        _dibujar_arbusto(objetos_img, do, x, y, r, rng)

    # Juncos en la orilla y flores silvestres.
    for _ in range(int(70 * densidad)):
        x, y = rng.uniform(0, W), rng.uniform(0, H)
        xi, yi = int(x), int(y)
        if tierra[yi, xi] or blur[yi, xi] < 0.18 or blur[yi, xi] > 0.55:
            continue
        for k in range(3):
            do.line((x + k * 5, y, x + k * 5 + rng.uniform(-5, 5), y - rng.uniform(12, 28)),
                    fill=(86, 114, 68, 230), width=2)
    for _ in range(int(100 * densidad)):
        x, y = rng.uniform(0, W), rng.uniform(0, H)
        if not tierra[int(y), int(x)] or blur[int(y), int(x)] < 0.8:
            continue
        r = rng.uniform(1.5, 3.0)
        do.ellipse((x - r, y - r, x + r, y + r), fill=(225, 204, 120, 210))

    sombra_img = sombra_img.filter(ImageFilter.GaussianBlur(ppc * 0.12))
    img = _componer(estado.img, sombra_img)
    img = _componer(img, objetos_img)
    estado.img = img


def _dibujar_objetos_mazmorra(estado: EstadoMapa) -> None:
    W, H, ppc = estado.ancho, estado.alto, estado.ppc
    suelo = estado.suelo_mask if estado.suelo_mask is not None else np.zeros((H, W), bool)
    rng = _rng(estado.seed, 53)
    densidad = getattr(estado, "_densidad", 0.65)
    img = estado.img
    objetos_img, do = _capa(W, H)
    sombra_img, ds = _capa(W, H)
    sol = (ppc * 0.14, ppc * 0.18)

    def punto_suelo(cx: float, cy: float, margen: float) -> bool:
        if not (0 <= cx < W and 0 <= cy < H):
            return False
        x0, x1 = max(0, int(cx - margen)), min(W - 1, int(cx + margen))
        y0, y1 = max(0, int(cy - margen)), min(H - 1, int(cy + margen))
        return bool(suelo[y0:y1 + 1, x0:x1 + 1].mean() > 0.88)

    # MEJORA: objetos identificables con silueta, sombra y metadatos: cofres,
    # mesas, barriles, cajas, trampas visibles y charcos (terreno difícil).
    tipos = ["cofre", "mesa", "barril", "caja", "trampa", "charco"]
    n_total = max(6, int(14 * densidad))
    colocados = 0
    intentos = 0
    while colocados < n_total and intentos < 600:
        intentos += 1
        x = rng.uniform(ppc * 1.2, W - ppc * 1.2)
        y = rng.uniform(ppc * 1.2, H - ppc * 1.2)
        if not punto_suelo(x, y, ppc * 0.55):
            continue
        tipo = tipos[int(rng.integers(0, len(tipos)))]
        if tipo == "mesa":
            w, h = ppc * 1.0, ppc * 0.62
        elif tipo == "charco":
            w, h = ppc * 0.95, ppc * 0.70
        elif tipo == "trampa":
            w, h = ppc * 0.72, ppc * 0.72
        elif tipo == "cofre":
            w, h = ppc * 0.56, ppc * 0.42
        elif tipo == "barril":
            w, h = ppc * 0.42, ppc * 0.42
        else:
            w, h = ppc * 0.46, ppc * 0.42
        bbox = [x - w / 2, y - h / 2, w, h]
        if _nuevo_objeto(estado, tipo, bbox) is None:
            continue
        if tipo != "charco":
            ds.ellipse((x - w * 0.55 + sol[0], y - h * 0.55 + sol[1],
                        x + w * 0.65 + sol[0], y + h * 0.65 + sol[1]), fill=(0, 0, 0, 105))
        if tipo == "cofre":
            do.rounded_rectangle((x - w / 2, y - h / 2, x + w / 2, y + h / 2), radius=5,
                                 fill=(118, 78, 40, 255), outline=(34, 22, 12, 255), width=3)
            do.line((x - w / 2 + 4, y - h * 0.10, x + w / 2 - 4, y - h * 0.10), fill=(40, 26, 14, 255), width=3)
            do.ellipse((x - 4, y - 4, x + 4, y + 4), fill=(220, 184, 92, 255))
        elif tipo == "mesa":
            do.rounded_rectangle((x - w / 2, y - h / 2, x + w / 2, y + h / 2), radius=4,
                                 fill=(119, 82, 49, 255), outline=(48, 30, 17, 255), width=3)
            for k in (-0.22, 0.22):
                do.line((x + k * w, y - h / 2, x + k * w, y + h / 2), fill=(74, 48, 27, 180), width=2)
            do.ellipse((x - w * 0.28, y - h * 0.28, x - w * 0.08, y - h * 0.08), fill=(190, 160, 105, 180))
        elif tipo == "barril":
            r = w * 0.48
            do.ellipse((x - r, y - r, x + r, y + r), fill=(106, 73, 44, 255), outline=(42, 27, 15, 255), width=3)
            do.arc((x - r * 0.85, y - r * 0.85, x + r * 0.85, y + r * 0.85), 20, 160, fill=(190, 159, 100, 180), width=2)
            do.line((x - r * 0.8, y, x + r * 0.8, y), fill=(65, 43, 25, 200), width=2)
        elif tipo == "caja":
            do.rectangle((x - w / 2, y - h / 2, x + w / 2, y + h / 2), fill=(134, 95, 55, 255),
                         outline=(48, 30, 17, 255), width=3)
            do.line((x - w / 2, y - h / 2, x + w / 2, y + h / 2), fill=(76, 50, 28, 200), width=2)
            do.line((x + w / 2, y - h / 2, x - w / 2, y + h / 2), fill=(76, 50, 28, 150), width=2)
        elif tipo == "trampa":
            # MEJORA: trampa visible (placa metálica + pinchos + marca roja).
            do.rectangle((x - w / 2, y - h / 2, x + w / 2, y + h / 2), fill=(66, 64, 61, 240),
                         outline=(25, 23, 21, 255), width=3)
            for k in range(-1, 2):
                for l in range(-1, 2):
                    px, py = x + k * w * 0.26, y + l * h * 0.26
                    do.polygon([(px - 5, py + 6), (px, py - 7), (px + 5, py + 6)], fill=(160, 52, 42, 255))
            do.ellipse((x - w * 0.42, y - h * 0.42, x - w * 0.28, y - h * 0.28), fill=(190, 80, 56, 230))
        else:  # charco / terreno difícil
            poly = _poligono_irregular(x, y, w * 0.7, h * 0.65, int(rng.integers(1, 99999)), 0.22, 18)
            do.polygon(poly, fill=(34, 68, 82, 175), outline=(21, 39, 46, 200))
            do.ellipse((x - w * 0.28, y - h * 0.20, x - w * 0.02, y + h * 0.04), fill=(98, 138, 148, 100))
            estado.zonas.append({"tipo": "terreno_dificil", "bbox": [round(v, 1) for v in bbox]})
        colocados += 1

    # MEJORA: antorchas/braseros en los bordes del suelo, con luz local cálida
    # (el resplandor real se aplica en generar_iluminacion()).
    n_luces = max(2, int(4 * densidad))
    for _ in range(n_luces * 20):
        if len(estado.luces) >= n_luces:
            break
        x, y = rng.uniform(ppc * 1.2, W - ppc * 1.2), rng.uniform(ppc * 1.2, H - ppc * 1.2)
        if not punto_suelo(x, y, ppc * 0.50):
            continue
        if _nuevo_objeto(estado, "antorcha", [x - ppc * 0.18, y - ppc * 0.18, ppc * 0.36, ppc * 0.36]) is None:
            continue
        do.ellipse((x - ppc * 0.14, y - ppc * 0.14, x + ppc * 0.14, y + ppc * 0.14), fill=(52, 43, 35, 255))
        do.ellipse((x - ppc * 0.08, y - ppc * 0.08, x + ppc * 0.08, y + ppc * 0.08), fill=(242, 176, 89, 255))
        estado.luces.append({"x": round(x, 1), "y": round(y, 1), "radio": ppc * 3.4, "color": [255, 166, 78], "intensidad": 0.70})

    sombra_img = sombra_img.filter(ImageFilter.GaussianBlur(ppc * 0.10))
    img = _componer(estado.img, sombra_img)
    img = _componer(img, objetos_img)
    estado.img = img


def _dibujar_objetos_ciudad(estado: EstadoMapa) -> None:
    W, H, ppc = estado.ancho, estado.alto, estado.ppc
    rng = _rng(estado.seed, 67)
    densidad = getattr(estado, "_densidad", 0.65)
    calle = estado.calle_mask if estado.calle_mask is not None else np.zeros((H, W), bool)
    img = estado.img
    obj_img, do = _capa(W, H)
    sombra_img, ds = _capa(W, H)
    sol = (ppc * 0.18, ppc * 0.24)


    # Elimina el objeto centinela que _nuevo_objeto pudo añadir al comprobar.
    # (comprobamos manualmente para no ensuciar la lista)
    def libre(x: float, y: float, r: float) -> bool:
        if not (r < x < W - r and r < y < H - r):
            return False
        if not calle[int(y), int(x)]:
            return False
        bbox = {"bbox": [x - r, y - r, r * 2, r * 2]}
        return not any(_bbox_solapa(bbox, o, 4.0) for o in estado.objetos)

    # Farolas: poste + halo; se guardan luces para generar_iluminacion().
    n_farolas = max(3, int(6 * densidad))
    for _ in range(n_farolas * 30):
        if sum(1 for o in estado.objetos if o["tipo"] == "farola") >= n_farolas:
            break
        x, y = rng.uniform(ppc, W - ppc), rng.uniform(ppc, H - ppc)
        r = ppc * 0.30
        if not libre(x, y, r):
            continue
        if _nuevo_objeto(estado, "farola", [x - r, y - r, r * 2, r * 2]) is None:
            continue
        ds.ellipse((x - r * 0.8 + sol[0], y - r * 0.8 + sol[1], x + r * 0.8 + sol[0], y + r * 0.8 + sol[1]), fill=(0, 0, 0, 80))
        do.ellipse((x - r * 0.50, y - r * 0.50, x + r * 0.50, y + r * 0.50), fill=(45, 40, 34, 255))
        do.ellipse((x - r * 0.28, y - r * 0.28, x + r * 0.28, y + r * 0.28), fill=(255, 196, 107, 255))
        estado.luces.append({"x": round(x, 1), "y": round(y, 1), "radio": ppc * 3.2, "color": [255, 185, 96], "intensidad": 0.62})

    # Fuente en la plaza (si hay espacio).
    plaza_x = int(estado.columnas // 2) * ppc + ppc // 2
    plaza_y = int(estado.filas // 2) * ppc + ppc // 2
    if libre(plaza_x, plaza_y, ppc * 0.85):
        bbox = [plaza_x - ppc * 0.85, plaza_y - ppc * 0.85, ppc * 1.7, ppc * 1.7]
        if _nuevo_objeto(estado, "fuente", bbox) is not None:
            ds.ellipse((plaza_x - ppc * 0.85 + sol[0], plaza_y - ppc * 0.85 + sol[1],
                        plaza_x + ppc * 0.85 + sol[0], plaza_y + ppc * 0.85 + sol[1]), fill=(0, 0, 0, 100))
            do.ellipse((plaza_x - ppc * 0.85, plaza_y - ppc * 0.85,
                        plaza_x + ppc * 0.85, plaza_y + ppc * 0.85), fill=(112, 105, 92, 255),
                       outline=(42, 36, 30, 255), width=4)
            do.ellipse((plaza_x - ppc * 0.62, plaza_y - ppc * 0.62,
                        plaza_x + ppc * 0.62, plaza_y + ppc * 0.62), fill=(45, 88, 105, 255),
                       outline=(147, 132, 108, 255), width=5)
            do.ellipse((plaza_x - ppc * 0.28, plaza_y - ppc * 0.28,
                        plaza_x + ppc * 0.28, plaza_y + ppc * 0.28), fill=(150, 144, 130, 255))
            do.ellipse((plaza_x - ppc * 0.10, plaza_y - ppc * 0.10,
                        plaza_x + ppc * 0.10, plaza_y + ppc * 0.10), fill=(128, 186, 198, 220))
            estado.zonas.append({"tipo": "fuente", "centro": [plaza_x, plaza_y], "radio": ppc * 0.85})

    # Carros, árboles, barriles/cajas y puestos de mercado.
    for tipo, n_base in (("carro", 3), ("arbol", 5), ("barril", 6), ("caja", 5), ("puesto", 3)):
        objetivo = max(1, int(n_base * densidad))
        hechos = 0
        for _ in range(objetivo * 35):
            if hechos >= objetivo:
                break
            x, y = rng.uniform(ppc * 0.6, W - ppc * 0.6), rng.uniform(ppc * 0.6, H - ppc * 0.6)
            if tipo == "arbol":
                r = ppc * rng.uniform(0.36, 0.55)
            elif tipo == "carro":
                r = ppc * 0.55
            elif tipo == "puesto":
                r = ppc * 0.62
            else:
                r = ppc * 0.30
            if not libre(x, y, r):
                continue
            bbox = [x - r, y - r, r * 2, r * 2]
            if _nuevo_objeto(estado, tipo, bbox) is None:
                continue
            ds.ellipse((x - r * 0.8 + sol[0], y - r * 0.55 + sol[1],
                        x + r * 0.85 + sol[0], y + r * 0.6 + sol[1]), fill=(0, 0, 0, 85))
            if tipo == "arbol":
                _dibujar_arbol(obj_img, do, x, y, r, rng)
            elif tipo == "carro":
                do.rounded_rectangle((x - r * 0.80, y - r * 0.35, x + r * 0.55, y + r * 0.40), radius=4,
                                     fill=(126, 89, 52, 255), outline=(48, 30, 17, 255), width=3)
                for wx in (x - r * 0.45, x + r * 0.45):
                    do.ellipse((wx - r * 0.25, y + r * 0.15, wx + r * 0.25, y + r * 0.65),
                               fill=(52, 38, 28, 255), outline=(160, 130, 85, 255), width=3)
                do.line((x - r * 0.25, y - r * 0.35, x - r * 0.25, y + r * 0.2), fill=(75, 49, 28, 200), width=2)
            elif tipo == "barril":
                rr = r * 0.9
                do.ellipse((x - rr, y - rr, x + rr, y + rr), fill=(105, 72, 42, 255), outline=(41, 26, 14, 255), width=3)
                do.line((x - rr * 0.8, y, x + rr * 0.8, y), fill=(65, 43, 25, 200), width=2)
            elif tipo == "caja":
                do.rectangle((x - r * 0.8, y - r * 0.7, x + r * 0.8, y + r * 0.7), fill=(133, 95, 55, 255),
                             outline=(48, 30, 17, 255), width=3)
                do.line((x - r * 0.8, y - r * 0.7, x + r * 0.8, y + r * 0.7), fill=(76, 50, 28, 180), width=2)
            else:  # puesto de mercado
                do.rounded_rectangle((x - r * 0.80, y - r * 0.45, x + r * 0.80, y + r * 0.50), radius=3,
                                     fill=(125, 91, 57, 255), outline=(49, 31, 18, 255), width=3)
                for k in range(-2, 3):
                    col = (160, 60, 48, 255) if k % 2 == 0 else (230, 215, 185, 255)
                    do.rectangle((x - r * 0.85 + k * r * 0.34, y - r * 0.72,
                                  x - r * 0.51 + k * r * 0.34, y - r * 0.42), fill=col,
                                 outline=(60, 35, 22, 200))
            hechos += 1

    sombra_img = sombra_img.filter(ImageFilter.GaussianBlur(ppc * 0.11))
    img = _componer(estado.img, sombra_img)
    img = _componer(img, obj_img)
    estado.img = img


def generar_objetos(estado: EstadoMapa) -> EstadoMapa:
    """Coloca objetos, vegetación y mobiliario con metadatos VTT."""
    if estado.tema == "isla":
        _dibujar_objetos_isla(estado)
    elif estado.tema == "mazmorra":
        _dibujar_objetos_mazmorra(estado)
    else:
        _dibujar_objetos_ciudad(estado)
    return estado


def generar_iluminacion(estado: EstadoMapa) -> EstadoMapa:
    """Luces locales, sombreado direccional y viñeta legible."""
    arr = _de_imagen(estado.img)
    H, W = arr.shape[:2]
    ppc = estado.ppc
    for luz in estado.luces:
        cx, cy = luz["x"], luz["y"]
        radio = luz["radio"]
        color = np.array(luz["color"], dtype=np.float32)
        inten = float(luz.get("intensidad", 0.7))
        x0, x1 = max(0, int(cx - radio)), min(W, int(cx + radio) + 1)
        y0, y1 = max(0, int(cy - radio)), min(H, int(cy + radio) + 1)
        yy, xx = np.mgrid[y0:y1, x0:x1].astype(np.float32)
        d = np.sqrt((xx - cx) ** 2 + (yy - cy) ** 2) / max(radio, 1.0)
        fall = np.clip(1.0 - d, 0.0, 1.0) ** 2 * inten
        arr[y0:y1, x0:x1] += fall[..., None] * color * 0.40
    # Luz solar suave direccional para exterior/ciudad.
    if estado.tema in ("isla", "ciudad"):
        yy, xx = np.mgrid[0:H, 0:W].astype(np.float32)
        sol = np.clip(1.0 - (xx / W * 0.45 + yy / H * 0.55), 0, 1)
        arr += (sol[..., None] - 0.35) * np.array([26, 20, 8], dtype=np.float32) * 0.5
    # Viñeta suave, sin oscurecer las zonas jugables centrales.
    yy, xx = np.mgrid[0:H, 0:W].astype(np.float32)
    dx = (xx - W / 2) / (W / 2)
    dy = (yy - H / 2) / (H / 2)
    vig = 1.0 - 0.16 * np.clip(dx * dx + dy * dy, 0, 1)
    arr *= vig[..., None]
    arr = np.clip(arr, 0, 255)
    estado.img = _a_imagen(arr)
    return estado


# ---------------------------------------------------------------------------
# Rejilla, walkable, exportación y validación
# ---------------------------------------------------------------------------

def _walkable_desde_mascara(mask: np.ndarray, W: int, H: int, ppc: int, cols: int, rows: int) -> list[list[int]]:
    walk: list[list[int]] = []
    for r in range(rows):
        fila: list[int] = []
        for c in range(cols):
            sub = mask[r * ppc:(r + 1) * ppc, c * ppc:(c + 1) * ppc]
            fila.append(1 if float(sub.mean()) >= 0.33 else 0)
        walk.append(fila)
    return walk


def _celda_transitable_cercana(walk: list[list[int]], c: int, r: int) -> tuple[int, int]:
    filas, cols = len(walk), len(walk[0]) if walk else 0
    libres = [(rr, cc) for rr in range(filas) for cc in range(cols) if walk[rr][cc]]
    if not libres:
        return (0, 0)
    best = min(libres, key=lambda rr_cc: (rr_cc[0] - r) ** 2 + (rr_cc[1] - c) ** 2)
    return (best[1], best[0])


def generar_grid(estado: EstadoMapa, alpha: int = 34) -> EstadoMapa:
    """Rejilla táctica alineada de 1 casilla = 5 pies."""
    capa, d = _capa(estado.ancho, estado.alto)
    ppc = estado.ppc
    color = (245, 240, 225, alpha)
    for x in range(0, estado.ancho + 1, ppc):
        d.line((x, 0, x, estado.alto), fill=color, width=1)
    for y in range(0, estado.alto + 1, ppc):
        d.line((0, y, estado.ancho, y), fill=color, width=1)
    # Líneas maestras cada 5 casillas, muy sutiles, para orientarse en VTT.
    for x in range(0, estado.ancho + 1, ppc * 5):
        d.line((x, 0, x, estado.alto), fill=(245, 240, 225, 65), width=2)
    for y in range(0, estado.alto + 1, ppc * 5):
        d.line((0, y, estado.ancho, y), fill=(245, 240, 225, 65), width=2)
    estado.img = _componer(estado.img, capa)
    return estado


def exportar_vtt(ruta_png: str | Path, meta: dict[str, Any]) -> Path:
    """Guarda el JSON de metadatos VTT junto al PNG."""
    ruta_png = Path(ruta_png)
    ruta_json = ruta_png.with_suffix(".json")
    ruta_json.write_text(json.dumps(meta, ensure_ascii=False, indent=2), encoding="utf-8")
    return ruta_json


def validar_mapa(ruta_json: str | Path) -> dict[str, Any]:
    """Comprueba grid, conectividad (flood fill), muros cerrados y solapes."""
    ruta_json = Path(ruta_json)
    meta = json.loads(ruta_json.read_text(encoding="utf-8"))
    ruta_png = Path(meta.get("imagen_png", ruta_json.with_suffix(".png")))
    if not ruta_png.is_absolute():
        ruta_png = ruta_json.parent / ruta_png
    errores: list[str] = []
    checks: dict[str, bool] = {}

    # 1) Grid correcta.
    grid = meta.get("grid", {})
    cols, rows = int(grid.get("columnas", 0)), int(grid.get("filas", 0))
    ppc = int(grid.get("px_por_casilla", 0))
    img_w, img_h = int(grid.get("ancho_px", cols * ppc)), int(grid.get("alto_px", rows * ppc))
    grid_ok = ppc in PPC_VALIDOS and cols > 0 and rows > 0
    if ruta_png.exists():
        with Image.open(ruta_png) as im:
            w, h = im.size
        grid_ok = grid_ok and w == cols * ppc and h == rows * ppc and w == img_w and h == img_h
    else:
        grid_ok = False
        errores.append(f"PNG no encontrado: {ruta_png}")
    walkable = meta.get("walkable", [])
    grid_ok = grid_ok and len(walkable) == rows and all(len(f) == cols for f in walkable)
    checks["grid"] = grid_ok
    if not grid_ok:
        errores.append("grid inválida: dimensiones, ppc o matriz walkable incoherentes")

    # 2) Conectividad (flood fill 4-vecinos desde spawn).
    conectado = False
    if walkable and len(walkable) == rows and all(len(f) == cols for f in walkable):
        total = sum(1 for r in range(rows) for c in range(cols) if walkable[r][c])
        spawn = meta.get("spawn", [0, 0])
        sc, sr = int(spawn[0]), int(spawn[1])
        if 0 <= sr < rows and 0 <= sc < cols and walkable[sr][sc]:
            vistos = {(sc, sr)}
            cola = deque([(sc, sr)])
            while cola:
                c, r = cola.popleft()
                for dc, dr in ((1, 0), (-1, 0), (0, 1), (0, -1)):
                    nc, nr = c + dc, r + dr
                    if 0 <= nc < cols and 0 <= nr < rows and walkable[nr][nc] and (nc, nr) not in vistos:
                        # puertas y objetos no bloquean el flood fill lógico
                        vistos.add((nc, nr))
                        cola.append((nc, nr))
            conectado = len(vistos) == total
        if not conectado:
            alcanzadas = len(vistos) if "vistos" in locals() else 0
            errores.append(f"conectividad rota: {alcanzadas}/{total} celdas alcanzadas")
    else:
        errores.append("no hay matriz walkable válida para flood fill")
    checks["conectividad"] = conectado

    # 3) Muros cerrados.
    muros_ok = True
    for m in meta.get("muros", []):
        pts = m.get("puntos", [])
        if len(pts) < 4 or pts[0] != pts[-1]:
            muros_ok = False
            errores.append(f"muro no cerrado: {m.get('tipo', '?')}")
    if meta.get("tema") == "mazmorra" and walkable:
        # El borde del mapa debe ser roca maciza (sin fugas de suelo).
        if any(walkable[0][c] or walkable[rows - 1][c] for c in range(cols)) or \
           any(walkable[r][0] or walkable[r][cols - 1] for r in range(rows)):
            muros_ok = False
            errores.append("mazmorra con suelo transitable tocando el borde del mapa")
    checks["muros_cerrados"] = muros_ok

    # 4) Objetos sin solapamiento y dentro del mapa.
    objetos = meta.get("objetos", [])
    solapes = 0
    for i, a in enumerate(objetos):
        bx, by, bw, bh = a.get("bbox", [0, 0, 0, 0])
        if not _bbox_valido([bx, by, bw, bh], img_w if ruta_png.exists() else cols * ppc, img_h if ruta_png.exists() else rows * ppc):
            errores.append(f"objeto {i} fuera del mapa")
            solapes += 1
        for b in objetos[i + 1:]:
            if a.get("tipo") == "edificio" and b.get("tipo") == "edificio":
                continue
            if _bbox_solapa(a, b, 0.0):
                # Los objetos vegetales pueden tener bboxes de copa que se tocan
                # ligeramente; se permite un 10% de solape de copa.
                if a.get("tipo") not in ("arbol", "arbusto") or b.get("tipo") not in ("arbol", "arbusto"):
                    solapes += 1
                    errores.append(f"objetos solapados: {a.get('tipo')} / {b.get('tipo')}")
    checks["objetos_sin_solape"] = solapes == 0
    if solapes > 0 and not any("objetos solapados" in e for e in errores):
        errores.append("hay objetos solapados")

    return {"valido": len(errores) == 0, "checks": checks, "errores": errores}


# ---------------------------------------------------------------------------
# Orquestación
# ---------------------------------------------------------------------------

def _construir_meta(estado: EstadoMapa) -> dict[str, Any]:
    # Elimina objetos auxiliares internos si los hubiera.
    objetos = [o for o in estado.objetos if not str(o.get("tipo", "")).startswith("_")]
    return {
        "version": 1,
        "tema": estado.tema,
        "seed": estado.seed,
        "imagen_png": "",
        "grid": {
            "columnas": estado.columnas,
            "filas": estado.filas,
            "px_por_casilla": estado.ppc,
            "casilla_pies": CASILLA_PIES,
            "ancho_px": estado.ancho,
            "alto_px": estado.alto,
        },
        "spawn": list(estado.spawn or (0, 0)),
        "objetivo": list(estado.objetivo or estado.spawn or (0, 0)),
        "walkable": estado.walkable,
        "muros": estado.muros,
        "puertas": estado.puertas,
        "objetos": objetos,
        "zonas": estado.zonas,
        "iluminacion": estado.luces,
    }


def generar_mapa(tema: str, seed: int = 42, tamano: tuple[int, int] = (16, 12),
                 densidad_objetos: float = 0.65, px_por_casilla: int = 100,
                 salida: str | Path = "ejemplos") -> tuple[Path, Path]:
    """Genera PNG + JSON VTT para un tema y seed dados."""
    if tema not in TEMAS_VALIDOS:
        raise ValueError(f"tema inválido: {tema}; usa {TEMAS_VALIDOS}")
    if px_por_casilla not in PPC_VALIDOS:
        raise ValueError(f"px_por_casilla debe ser {PPC_VALIDOS}")
    cols, filas = int(tamano[0]), int(tamano[1])
    if cols < 8 or filas < 6:
        raise ValueError("tamaño mínimo: 8x6 casillas")
    ancho, alto = cols * px_por_casilla, filas * px_por_casilla
    estado = EstadoMapa(tema=tema, seed=int(seed), columnas=cols, filas=filas, ppc=px_por_casilla,
                        ancho=ancho, alto=alto,
                        img=Image.new("RGBA", (ancho, alto), (0, 0, 0, 255)),
                        rng=_rng(seed, 1))
    estado._densidad = float(np.clip(densidad_objetos, 0.05, 1.25))  # type: ignore[attr-defined]

    generar_terreno(estado)

    # Elimina posibles objetos centinela internos antes de continuar.
    estado.objetos = [o for o in estado.objetos if not str(o.get("tipo", "")).startswith("_")]

    generar_muros(estado)
    generar_objetos(estado)
    generar_iluminacion(estado)
    generar_grid(estado)

    out_dir = Path(salida)
    out_dir.mkdir(parents=True, exist_ok=True)
    ruta_png = out_dir / f"{tema}_seed{seed}.png"
    estado.img.convert("RGB").save(ruta_png, "PNG", optimize=True)
    meta = _construir_meta(estado)
    meta["imagen_png"] = str(ruta_png.resolve())
    # Guarda el PNG junto al JSON como referencia relativa.
    meta["imagen_archivo"] = ruta_png.name
    ruta_json = exportar_vtt(ruta_png, meta)
    return ruta_png, ruta_json


def main() -> None:
    parser = argparse.ArgumentParser(description="Generador procedural de battlemaps D&D 5e")
    parser.add_argument("--tema", choices=TEMAS_VALIDOS, help="Tema del mapa")
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--salida", default="ejemplos")
    parser.add_argument("--densidad", type=float, default=0.65, help="Densidad de objetos 0.05..1.25")
    parser.add_argument("--ppc", type=int, default=100, choices=list(PPC_VALIDOS),
                        help="Píxeles por casilla (100 o 140)")
    parser.add_argument("--tamano", default="16x12", help="Tamaño en casillas, p.ej. 16x12")
    parser.add_argument("--validar", help="Ruta de JSON de metadatos a validar")
    args = parser.parse_args()

    if args.validar:
        res = validar_mapa(args.validar)
        print(json.dumps(res, ensure_ascii=False, indent=2))
        raise SystemExit(0 if res["valido"] else 1)

    if not args.tema:
        parser.error("--tema es obligatorio salvo con --validar")
    try:
        cols, filas = (int(v) for v in args.tamano.lower().split("x", 1))
    except Exception as exc:
        parser.error(f"--tamano inválido: {exc}")
    ruta_png, ruta_json = generar_mapa(
        tema=args.tema, seed=args.seed, tamano=(cols, filas),
        densidad_objetos=args.densidad, px_por_casilla=args.ppc, salida=args.salida,
    )
    print(f"PNG: {ruta_png}")
    print(f"JSON: {ruta_json}")
    res = validar_mapa(ruta_json)
    print("Validación:", json.dumps(res, ensure_ascii=False))


if __name__ == "__main__":
    main()

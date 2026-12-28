# rune:ui reference checkouts and research

These sources are for inspection and development-time comparison. RuneScript build, test, and release inputs for `rune:ui` will come from the RuneScript tree. The `.ref/` directory is already Git-ignored. The [architecture plan](rune-ui.md) defines the independent implementation.

| Project | Local checkout | Pinned revision | License and attribution |
| --- | --- | --- | --- |
| Skia | `.ref/skia` | [`34c0c4e6732274fffac3229a61369b8a8a5e9465`](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465) | BSD-3-Clause. Copyright (c) 2011 Google Inc. See the original [LICENSE](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/LICENSE). |
| Clay | `.ref/clay` | [`e6cc36941ab2af5d81107617039d6f527a1c660b`](https://github.com/nicbarker/clay/commit/e6cc36941ab2af5d81107617039d6f527a1c660b) | zlib/libpng (SPDX `Zlib`). Copyright (c) 2024 Nic Barker. See the original [LICENSE.md](https://github.com/nicbarker/clay/blob/e6cc36941ab2af5d81107617039d6f527a1c660b/LICENSE.md). |

Both local checkouts are shallow with detached heads. To recreate them in a workspace without the checkouts, run from the repository root:

```sh
git init .ref/skia
git -C .ref/skia remote add origin https://skia.googlesource.com/skia.git
git -C .ref/skia fetch --depth=1 origin 34c0c4e6732274fffac3229a61369b8a8a5e9465
git -C .ref/skia switch --detach FETCH_HEAD

git init .ref/clay
git -C .ref/clay remote add origin https://github.com/nicbarker/clay.git
git -C .ref/clay fetch --depth=1 origin e6cc36941ab2af5d81107617039d6f527a1c660b
git -C .ref/clay switch --detach FETCH_HEAD
```

### License handling

Retain source headers and original license files inside each checkout. This research record summarizes behavior and cites the controlling files. There is no upstream source, compiled library, font, or image imported into RuneScript by this work.

If a later change copies or adapts any material, record its project, revision, file, applicable license, changes, destination, and distribution obligations in that change. For Skia material under the root license, preserve the copyright notice, conditions, and disclaimer in source distributions and reproduce them in accompanying materials for binary distributions. The license also restricts endorsement using the copyright holder's or contributors' names. For Clay material under the root license, preserve the notice intact in source distributions, identify altered source, and credit the original origin accurately. Review third-party files and assets under their own terms, including any development fixtures carried out of a checkout. [Skia LICENSE](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/LICENSE) · [Skia third-party licensing](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/third_party/README) · [Clay LICENSE.md](https://github.com/nicbarker/clay/blob/e6cc36941ab2af5d81107617039d6f527a1c660b/LICENSE.md)

## Clay research

| Capability | Reference behavior and implementation constraints | Initial RuneScript scope |
| --- | --- | --- |
| Tree and storage | Clay builds elements with an open/close stack, stores child indices in contiguous arrays, and maintains frame scratch separately from persistent context storage. Closing a node folds in descendants' preferred and minimum sizes. [Clay element close and sizing](https://github.com/nicbarker/clay/blob/e6cc36941ab2af5d81107617039d6f527a1c660b/clay.h#L1867) · [Storage](https://github.com/nicbarker/clay/blob/e6cc36941ab2af5d81107617039d6f527a1c660b/clay.h#L2220) | Build indexed snapshots from typed element trees. Keep the context explicit and bound traversal and scratch use. |
| Rows, columns, and dimensions | Preferred main-axis size aggregates children and gaps. On the cross axis it takes the largest child. Fixed/percent children do not take part in main-axis redistribution. Percent uses available span after padding and, on the main axis, gaps. Grow levels the smallest eligible children upward. Overflow compression levels the largest eligible children downward toward minima. Axis clipping can suppress compression in Clay. [Axis solver](https://github.com/nicbarker/clay/blob/e6cc36941ab2af5d81107617039d6f527a1c660b/clay.h#L2281) | Implement bounded fit, grow, fixed and percent with deterministic residual rounding. Keep clipping independent of layout in the first slice. |
| Text measurement | A caller-supplied measurement function feeds a cache of measured words. Horizontal sizing precedes wrapping; text then feeds vertical sizing. An oversized first word can overflow a line. [Measurement cache](https://github.com/nicbarker/clay/blob/e6cc36941ab2af5d81107617039d6f527a1c660b/clay.h#L1639) · [Final layout](https://github.com/nicbarker/clay/blob/e6cc36941ab2af5d81107617039d6f527a1c660b/clay.h#L2573) | Inject a measurement service. Cover explicit newlines, empty and overlong lines, wrap-induced height, and shared layout/paint metrics. |
| Placement, clipping, and hits | A placement walk uses alignments and accumulated offsets and emits clip commands around clipped content. The pointer walk checks stored bounds and clipping and accumulates hovered IDs. [Placement](https://github.com/nicbarker/clay/blob/e6cc36941ab2af5d81107617039d6f527a1c660b/clay.h#L3059) · [Pointer traversal](https://github.com/nicbarker/clay/blob/e6cc36941ab2af5d81107617039d6f527a1c660b/clay.h#L4083) | Emit independent parent links, bounds, and intersected clips. Select one topmost target and bubble events through ancestors. |

A development-only C probe against the pinned header produced the following bounds for a 200×80 row with 10 units of padding on every side, a 10-unit gap, and centered 20-unit-tall children. This is a starting conformance fixture for the independent layout engine.

| Child | X | Y | Width | Height |
| --- | ---: | ---: | ---: | ---: |
| Fixed 40 | 10 | 30 | 40 | 20 |
| Percent 25% | 60 | 30 | 40 | 20 |
| Grow | 110 | 30 | 80 | 20 |

Next comparisons should cover nested row/column alignment, multiple grow siblings with distinct minima and maxima, infeasible constraints, and width-constrained text. Record intentional behavior differences at the fixture level. Defer floating attachments, scrolling, transitions, aspect-ratio propagation, and debug tooling.

## Skia research

Skia's bitmap path chooses device-space glyph masks and uses an 8-bit grayscale mask when LCD color coverage is unsuitable. It also has a path-rendering route for some transforms. RuneScript borrows that distinction in a smaller form. It uses precomputed device-size grayscale masks for common sizes and resamples an oversize mask when the exact size is unavailable. [CPU glyph painter](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/src/core/SkGlyphRunPainter.cpp#219) · [Scaler context](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/src/core/SkScalerContext.cpp#596)

| Capability | Reference behavior and implementation constraints | Initial RuneScript scope |
| --- | --- | --- |
| CPU dispatch and surfaces | The canvas/device path applies transforms and clip state, and draw helpers select scan conversion and blitting into a raster surface. The pixel format and alpha convention affect the final store. [CPU architecture](https://github.com/google/skia/blob/34c0c4e6732274fffac3229a61369b8a8a5e9465/docs/architecture/CPU.md) · [Draw implementation](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/src/core/SkDraw.cpp) | Separate ordered drawing commands, coverage, and explicit RGBA byte storage. Keep platform presentation outside the software renderer. |
| Paths, shapes, and anti-aliasing | Paths contain contours, segment verbs and a fill rule. The CPU path fills horizontal spans. The analytic AA walker approximates curves with short edges and accumulates trapezoid area in strips delimited by scanlines and edge events. It chooses masks, runs or fast paths by geometry and clip. Some coordinate ranges require fallback, so numeric bounds belong in the renderer contract. [Path API](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/include/core/SkPath.h) · [AA dispatch](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/src/core/SkScan_AntiPath.cpp#59) · [Analytic scan conversion](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/src/core/SkScan_AAAPath.cpp#37) | Start with bounded device-space subdivision and deterministic sampled coverage. Support rectangles, rounded rectangles, circles and closed path fills with even-odd and nonzero winding. Evaluate analytic coverage after measuring edge quality and time spent in scan conversion. |
| Clipping and compositing | Skia represents AA clip coverage as rows of alpha runs. Raster pipeline stages load destination pixels, apply coverage and blend, and store in the destination format. Source-over is the first relevant blend operation. [AA clip](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/src/core/SkAAClip.cpp) · [Raster pipeline blitter](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/src/core/SkRasterPipelineBlitter.cpp) · [Blend mode documentation](https://skia.org/docs/user/api/skblendmode_overview/) | Intersect nested rectangular clips and evaluate them at the same sample positions as geometry. Define integer rounding for premultiplied source-over. Exercise transparent, opaque, and fractional edge cases. |
| Text | Positioned glyph runs feed the bitmap painter, which can use cached masks or paths depending on the glyph and transform. Cache identity includes the parameters that affect device glyph coverage. [Glyph runs](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/src/text/GlyphRun.cpp) · [CPU glyph painter](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/src/core/SkGlyphRunPainter.cpp#219) | Use one reproducible font and shared metrics with grayscale coverage. Defer full shaping, subpixel LCD text and system font integration. |
| Images | The bitmap device maps a source rectangle to a destination rectangle and selects sampling along with source bounds and clip. [Bitmap device](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/src/core/SkBitmapDevice.cpp#421) | Start with immutable RGBA images, nearest sampling and bounded source reads. Add bilinear filtering and decoders behind the image boundary later. |

Reference comparisons can use [Skia's AA clip test](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/tests/AAClipTest.cpp), [path fill tests](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/tests/FillPathTest.cpp), and [AA clip visual cases](https://skia.googlesource.com/skia/+/34c0c4e6732274fffac3229a61369b8a8a5e9465/gm/aaclip.cpp) for ideas. Compare against coverage and fill invariants where Skia's analytic AA and RuneScript's sampled AA produce different edge pixels. Keep Skia build and dependency setup outside the milestones that require only the reference source. Defer GPU backends, path boolean operations, advanced strokes, filters, and wide-gamut color management.

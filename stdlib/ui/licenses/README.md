# rune:ui font sources

The bundled glyph masks and advance tables derive from the regular faces of Open Sans and JetBrains Mono. The original font software carries the SIL Open Font License 1.1. The notices accompanying this distribution are [Open Sans OFL](OpenSans-OFL.txt) and [JetBrains Mono OFL](JetBrainsMono-OFL.txt).

| Typeface | Source file used | Source SHA-256 |
| --- | --- | --- |
| [Open Sans](https://github.com/googlefonts/opensans) | Open Sans variable TrueType, default axes, font version 3.003 | `36643644f318a812aab2d2ed3bb98f8cf0872527f835fe9398d95fe6b9adb878` |
| [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono/tree/v2.304) | JetBrainsMono-Regular.ttf, version 2.304 | `a0bf60ef0f83c5ed4d7a75d45838548b1f6873372dfac88f71804491898d138f` |

The [atlas generator](../../../scripts/ui/font-atlas.py) uses Pillow and FreeType at generation time. It subsets printable ASCII, generates 8-bit grayscale masks and advances at 10, 14, 18 and 28 pixels, and emits the tables as RuneScript source. Application builds use the resulting tables with no runtime FreeType requirement.

# Re::Rack — Visual Identity

**Version 1.0 · Internal product identity · Design specification**

![Re::Rack dark wordmark](assets/wordmark-dark.png)

## 1. Purpose and positioning

Re::Rack is a self-hosted, Docker-deployed web application for infrastructure and operations teams. It plans and reserves physical datacenter space before hardware arrives. Its scope includes buildings, floors, rooms, racks, rack spaces, tables and storage areas; power outlets, PDUs and cables; project ownership, colour coding and tags; role-based reservation approvals; expiry and electrical overload alerts; scheduled PDF/SVG reports; and reusable building templates.

The identity should communicate order, modularity, precision and operational readiness. It is an internal engineering tool, not a consumer or sales product. Avoid decorative server illustrations, gradients, decorative or 3D shadows and 3D effects. The interface's soft structural shadows are recorded in [DESIGN.md](DESIGN.md).

## 2. Name and symbol

The name is written **Re::Rack**, with exact capitalisation and a double colon. It combines re-racking (redistributing equipment) with code-like namespace syntax. The original logo uses two inward-facing square brackets and four solid squares.

![Original logo](assets/original-logo.png)

The brackets suggest rack uprights and programming syntax; the 2×2 grid echoes the double colon and modular physical spaces. The original is a strong starting point, although four identical squares can read as a generic dashboard or window icon.

## 3. Concept exploration

| A — The Namespace | B — The Rack | C — The Allocation | D — The Reservation |
| --- | --- | --- | --- |
| ![A](assets/concept-namespace.png) | ![B](assets/concept-rack.png) | ![C](assets/concept-allocation.png) | ![D](assets/concept-reservation.png) |
| Balanced evolution of the original. | Horizontal rack units and an unfilled slot. | Three occupied modules and a dashed allocation. | Three solid modules and one outlined reservation. |

**Selected direction: D — The Reservation.** The outlined lower-right square represents a space set aside for hardware that has not yet arrived. The distinction is symbolic, not a mandatory mapping to live reservation states. The continuous outline is simpler than a dashed outline at small sizes.

## 4. Logo system

![Dark wordmark](assets/wordmark-dark.png)
![Light wordmark](assets/wordmark-light.png)

Use the standalone symbol for favicons and collapsed navigation; use the horizontal wordmark for documentation and headers. Highlight only the `::` in the wordmark with the theme accent. The primary symbol is monochrome, flat and transparent. The reference SVG uses a 100 × 100 viewBox; keep its proportions, square-grid arrangement and outlined lower-right module intact. Allow at least 10% of the symbol width as external clear space where possible. Do not stretch, rotate, add effects or fill the reserved module.

## 5. Colour system

Use Catppuccin Mauve as the theme-adaptive identity accent. Base, Mantle and Text retain their theme roles.

| Theme | Base | Mantle | Text | Mauve |
| --- | --- | --- | --- | --- |
| Latte | `#eff1f5` | `#e6e9ef` | `#4c4f69` | `#8839ef` |
| Frappé | `#303446` | `#292c3c` | `#c6d0f5` | `#ca9ee6` |
| Macchiato | `#24273a` | `#1e2030` | `#cad3f5` | `#c6a0f6` |
| Mocha | `#1e1e2e` | `#181825` | `#cdd6f4` | `#cba6f7` |

![Palette](assets/palette.png)

Use the `logo-currentColor.svg` geometry inline in the application and set its CSS colour to the active Mauve token. When loaded as an external image, use the theme-specific SVG or PNG instead. Preserve independent semantic colours for warnings, errors and availability; do not rely on colour alone for state.

Palette reference: [Catppuccin](https://github.com/catppuccin/catppuccin).

## 6. Typography

- **JetBrains Mono**, semibold: wordmark, rack identifiers, U positions, equipment references and project codes.
- **Inter**, regular/medium: navigation, forms, tables, descriptions and reports.

![Typography](assets/typography.png)

The supplied wordmark previews use DejaVu Sans Mono as a local fallback because JetBrains Mono was not available in the rendering environment. Inter is used for the interface typography sample. Production uses the intended fonts, self-hosted under `frontend/static/fonts/` (OFL): Inter Regular, Medium, SemiBold and Bold, JetBrains Mono SemiBold.

## 7. Application and scale

![Size test](assets/size-test.png)

The 16–96 px sample illustrates the intended range. At 24 px and below the 100-unit geometry blurs the outline, so the application draws the symbol on a 24 px grid instead: same layout, whole-pixel edges, a 1 px ring (`frontend/src/lib/Logo.svelte`).

![Interface mockup](assets/interface-mockup.png)

The mockup is illustrative, not a screenshot of the existing application. Its metrics and rack contents are fictional. Use the accent sparingly for the identity, active navigation and relevant highlights. Extend the reserved-module motif into loading states and empty states only where useful.

## 8. Voice and signature

**Plan. Reserve. Deploy.** is the recommended signature: short, operational and aligned with the application workflow. Alternatives considered: Space before hardware; Infrastructure, organized; Every rack. Every unit; Rack with intent; Your infrastructure, mapped.

![Login branding](assets/login-branding.png)

## 9. Asset usage and implementation

- `assets/logo-currentColor.svg`: theme-adaptive inline symbol.
- `assets/logo-{latte,frappe,macchiato,mocha}.{svg,png}`: transparent production symbol candidates; PNGs are 1000 × 1000.
- `assets/concept-*.{svg,png}`: four exploration concepts; D is the selected direction.
- `assets/wordmark-{dark,light}.{svg,png}`: wordmark previews on theme backgrounds.
- `assets/palette.png`, `typography.png`, `size-test.png`, `interface-mockup.png`, `login-branding.png`: individual documentation visuals.
- `assets/original-logo.png`: original supplied reference, unchanged.

Keep this document and the assets directory together so relative image links work in the repository. How the identity is applied across the interface (tokens, components, states) is in [DESIGN.md](DESIGN.md).

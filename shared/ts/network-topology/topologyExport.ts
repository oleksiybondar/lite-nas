/** Serializes SVG as a standalone image without external styles or resources. */
function svgBlob(svg: SVGSVGElement): Blob {
  return new Blob([new XMLSerializer().serializeToString(svg)], {
    type: "image/svg+xml;charset=utf-8",
  });
}

/** Rasterizes the SVG locally, with dimensions bounded for browser canvas implementations. */
async function rasterize({
  svg,
  width,
  height,
}: {
  svg: SVGSVGElement;
  width: number;
  height: number;
}): Promise<Blob> {
  const scale = Math.min(2, 4096 / Math.max(width, height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(width * scale));
  canvas.height = Math.max(1, Math.round(height * scale));
  // Size the SVG image before decoding, retaining its original viewBox.
  svg.setAttribute("width", String(canvas.width));
  svg.setAttribute("height", String(canvas.height));
  const source = URL.createObjectURL(svgBlob(svg));
  try {
    const image = new Image();
    image.src = source;
    await image.decode();
    const context = canvas.getContext("2d");
    if (!context) throw new Error("Canvas unavailable");
    context.drawImage(image, 0, 0, canvas.width, canvas.height);
    return await new Promise((resolve, reject) => {
      canvas.toBlob((png) => {
        if (png) resolve(png);
        else reject(new Error("PNG encoding failed"));
      }, "image/png");
    });
  } finally {
    URL.revokeObjectURL(source);
  }
}

/** Downloads a self-contained snapshot of the topology in the selected format. */
export async function downloadTopology(
  source: SVGSVGElement,
  format: "png" | "svg",
  filename: string,
): Promise<void> {
  const svg = source.cloneNode(true) as SVGSVGElement;
  svg.removeAttribute("style");
  svg.querySelectorAll("a").forEach((link) => {
    link.removeAttribute("href");
  });
  const { width, height } = source.viewBox.baseVal;
  const diagram = { svg, width, height };
  const blob = format === "png" ? await rasterize(diagram) : svgBlob(diagram.svg);
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = `${filename}.${format}`;
  document.body.append(anchor);
  anchor.click();
  anchor.remove();
  // Give the browser time to resolve the URL for the download.
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

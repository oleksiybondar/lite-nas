import { useLanguage } from "@lite-nas/language";
import ZoomInIcon from "@mui/icons-material/ZoomIn";
import ZoomOutIcon from "@mui/icons-material/ZoomOut";
import { Box, Button, IconButton, Stack } from "@mui/material";
import { type ReactElement, useMemo, useRef, useState } from "react";
import type { TopologySnapshot } from "./schemas";
import { TopologyCanvas } from "./TopologyCanvas";
import { TopologyExport } from "./TopologyExport";
import { buildTopologyGraph, type TopologyGraph } from "./topologyGraph";

/** Accepts either an inventory for automatic layout or a diagram with explicit positions. */
type Props = {
  title: string;
  exportName?: string;
  exportDisabled?: boolean;
} & ({ snapshot: TopologySnapshot; graph?: never } | { graph: TopologyGraph; snapshot?: never });

/** Displays the supplied network and exports the rendered SVG or PNG without fetching data. */
export function NetworkTopology({
  title,
  exportName = "network-topology",
  exportDisabled = false,
  snapshot,
  graph,
}: Props): ReactElement {
  const { getLabel } = useLanguage();
  const host = getLabel("docker.topologyHost");
  const diagram = useRef<SVGSVGElement>(null);
  const [zoom, setZoom] = useState(100);
  const layout = useMemo(
    () => (snapshot ? buildTopologyGraph(snapshot, host) : graph),
    [graph, host, snapshot],
  );
  return (
    <Stack spacing={2}>
      <Stack direction="row" spacing={2} flexWrap="wrap" alignItems="center" useFlexGap>
        <TopologyExport diagram={diagram} disabled={exportDisabled} filename={exportName} />
        <Stack direction="row" alignItems="center">
          <IconButton
            aria-label={getLabel("docker.topologyZoomOut")}
            disabled={zoom === 25}
            onClick={() => setZoom((value) => Math.max(25, value - 25))}
          >
            <ZoomOutIcon />
          </IconButton>
          <Button aria-label={getLabel("docker.topologyZoomReset")} onClick={() => setZoom(100)}>
            {zoom}%
          </Button>
          <IconButton
            aria-label={getLabel("docker.topologyZoomIn")}
            disabled={zoom === 200}
            onClick={() => setZoom((value) => Math.min(200, value + 25))}
          >
            <ZoomInIcon />
          </IconButton>
        </Stack>
      </Stack>
      <Box sx={{ overflow: "auto" }}>
        <TopologyCanvas graph={layout} title={title} diagram={diagram} zoom={zoom} />
      </Box>
    </Stack>
  );
}

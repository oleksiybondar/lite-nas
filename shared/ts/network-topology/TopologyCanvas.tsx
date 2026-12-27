import { useLanguage } from "@lite-nas/language";
import { alpha, type Palette, useTheme } from "@mui/material/styles";
import { type ReactElement, type RefObject, useState } from "react";
import type { GraphLink, GraphNode, Point, TopologyGraph } from "./topologyGraph";

const icons: Record<GraphNode["kind"], string> = {
  host: "M3 3h18v7H3z M3 14h18v7H3z M6 6.5h2 M6 17.5h2",
  router: "M2 12h20v8H2z M6 12V6m12 6V6 M6 16h1m4 0h1m4 0h1",
  machine: "M2 3h20v13H2z M12 16v5m-6 0h12",
  interface: "M5 3h14v11h-4v4H9v-4H5z M9 6v4m3-4v4m3-4v4",
  internet:
    "M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0z M2 12h20 M12 2c6 6 6 14 0 20M12 2c-6 6-6 14 0 20",
};

const originLabels = {
  "lite-nas": "docker.topologyLiteNasContainer",
  "third-party": "docker.topologyThirdPartyContainer",
  unknown: "docker.topologyUnknownOrigin",
};

/** Maps container provenance to an icon color shared by nodes and the legend. */
function originColor(origin: GraphNode["origin"], palette: Palette): string {
  if (origin === "third-party") {
    return palette.mode === "light" ? palette.warning.dark : palette.warning.main;
  }
  return origin === "unknown" ? palette.text.secondary : palette.primary.main;
}

/** Offsets the edge ends to stop at the icon instead of its center. */
function iconEdge([x, y]: Point, [nextX, nextY]: Point): Point {
  const length = Math.hypot(nextX - x, nextY - y) || 1;
  return [x + (31 * (nextX - x)) / length, y + (31 * (nextY - y)) / length];
}

/** Resolves the wire and finds its longest span for the optional address. */
function wireGeometry(link: GraphLink, nodes: Map<string, GraphNode>) {
  const from = nodes.get(link.from);
  const to = nodes.get(link.to);
  if (!from || !to) return undefined;
  const via = link.via ?? [];
  const points = [
    iconEdge(from.at, via[0] ?? to.at),
    ...via,
    iconEdge(to.at, via.at(-1) ?? from.at),
  ];
  const spans = points.slice(1).map((point, index) => ({
    a: points[index],
    b: point,
    span: Math.hypot(point[0] - points[index][0], point[1] - points[index][1]),
  }));
  const { a, b } = spans.reduce((longest, span) => (span.span > longest.span ? span : longest));
  return { points, a, b };
}

/** Stacks separate addresses at their endpoint so adjacent labels stay distinct. */
function WireLabel({
  label,
  at: [x, y],
  stacked,
}: {
  label?: string;
  at: Point;
  stacked: boolean;
}): ReactElement | null {
  const { palette } = useTheme();
  if (!label) return null;
  const lines = stacked ? [...new Set(label.split(" · "))] : [label];
  return (
    <text
      textAnchor="middle"
      fontSize="11"
      fill={palette.text.secondary}
      stroke={palette.background.default}
      strokeWidth="4"
      paintOrder="stroke"
    >
      {lines.map((line, index) => (
        <tspan key={line} x={x} y={y - (lines.length - 1 - index) * 13}>
          {line}
        </tspan>
      ))}
    </text>
  );
}

/** Draws one wire and labels it along its longest span. */
function Wire({
  link,
  nodes,
  focused,
  color,
}: {
  link: GraphLink;
  nodes: Map<string, GraphNode>;
  focused: boolean;
  color: string;
}): ReactElement | null {
  const shape = wireGeometry(link, nodes);
  if (!shape) return null;
  const { points, a, b } = shape;
  const [labelX, labelY] = link.labelAt ?? [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2 - 7];
  return (
    <g data-source={link.from} data-target={link.to} data-network={link.network}>
      <polyline
        points={points.map((point) => point.join(",")).join(" ")}
        fill="none"
        stroke={color}
        strokeDasharray={link.kind === "host-resource" ? "5 4" : undefined}
        strokeWidth={focused ? 3 : 1.6}
        strokeLinejoin="round"
      />
      <WireLabel label={link.label} at={[labelX, labelY]} stacked={Boolean(link.labelAt)} />
    </g>
  );
}

/** Shortens long inventory identifiers without distorting the remaining glyphs. */
function displayLabel(value: string, maximum: number): string {
  return value.length > maximum ? `${value.slice(0, maximum - 1)}…` : value;
}

/** Displays the node name and a concise interface or service detail. */
function NodeLabels({ node }: { node: GraphNode }): ReactElement {
  const { palette } = useTheme();
  return (
    <>
      <text
        y="48"
        textAnchor="middle"
        fontSize="13"
        fontWeight="600"
        fill={palette.text.primary}
        stroke={palette.background.default}
        strokeWidth="4"
        paintOrder="stroke"
      >
        {displayLabel(node.name, 28)}
      </text>
      {node.detail && (
        <text y="65" textAnchor="middle" fontSize="10" fill={palette.text.secondary}>
          {displayLabel(node.detail, 34)}
        </text>
      )}
    </>
  );
}

/** Draws an SVG link so the node can be selected with a pointer or keyboard. */
function Node({
  node,
  selected,
  onSelect,
}: {
  node: GraphNode;
  selected: boolean;
  onSelect: () => void;
}): ReactElement {
  const { palette } = useTheme();
  const color = originColor(node.origin, palette);
  return (
    <a
      href={`#${encodeURIComponent(node.id)}`}
      data-node-id={node.id}
      aria-label={node.name}
      aria-current={selected ? "true" : undefined}
      onClick={(event) => {
        event.preventDefault();
        onSelect();
      }}
    >
      <g transform={`translate(${node.at.join(" ")})`}>
        <title>{[node.name, node.detail].filter(Boolean).join(" · ")}</title>
        <circle
          r="30"
          fill={selected ? alpha(color, 0.18) : palette.background.paper}
          stroke={selected || node.origin === "third-party" ? color : palette.text.secondary}
          strokeWidth={selected ? 3 : 1}
        />
        <path
          d={icons[node.kind]}
          transform="translate(-15.6 -15.6) scale(1.3)"
          fill="none"
          stroke={color}
          strokeWidth="1.6"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <NodeLabels node={node} />
      </g>
    </a>
  );
}

/** Draws the container color key inside the SVG so it is included in exports. */
function ContainerLegend({
  origins,
  top,
}: {
  origins: (keyof typeof originLabels)[];
  top: number;
}): ReactElement {
  const { getLabel } = useLanguage();
  const { palette } = useTheme();
  return (
    <g transform={`translate(32 ${top})`}>
      {origins.map((origin, index) => (
        <g key={origin} transform={`translate(0 ${index * 22})`}>
          <path
            d={icons.machine}
            fill="none"
            stroke={originColor(origin, palette)}
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
          <text x="32" y="16" fontSize="13" fill={palette.text.primary}>
            {getLabel(originLabels[origin])}
          </text>
        </g>
      ))}
    </g>
  );
}

/** Labels the planned topology's zones and isolation policy. */
function Captions({ captions }: { captions: TopologyGraph["captions"] }): ReactElement {
  const { palette } = useTheme();
  return (
    <g>
      {captions?.map(({ text, at }) => (
        <text
          key={text}
          x={at[0]}
          y={at[1]}
          textAnchor="middle"
          fill={palette.text.secondary}
          stroke={palette.background.default}
          strokeWidth="4"
          paintOrder="stroke"
          fontSize="14"
          fontWeight="600"
        >
          {text}
        </text>
      ))}
    </g>
  );
}

/** Assigns distinct theme-appropriate colors in stable network-ID order. */
function networkColors(links: GraphLink[], mode: "light" | "dark"): Map<string, string> {
  const ids = [...new Set(links.flatMap(({ network }) => (network ? [network] : [])))].sort();
  return new Map(
    ids.map((id, index) => [
      id,
      `hsl(${(index * 360) / ids.length}, 75%, ${mode === "dark" ? 70 : 28}%)`,
    ]),
  );
}

/** Lists the known container categories and includes unknown origin when present. */
function legendOrigins(nodes: GraphNode[]): (keyof typeof originLabels)[] {
  if (!nodes.some(({ origin }) => origin)) return [];
  return nodes.some(({ origin }) => origin === "unknown")
    ? ["lite-nas", "third-party", "unknown"]
    : ["lite-nas", "third-party"];
}

/** Draws the same SVG used for export, with a connection highlight on selection. */
export function TopologyCanvas({
  graph,
  title,
  diagram,
  zoom = 100,
}: {
  graph: TopologyGraph;
  title: string;
  diagram: RefObject<SVGSVGElement>;
  zoom?: number;
}): ReactElement {
  const { palette, typography } = useTheme();
  const [selected, setSelected] = useState<string>();
  const nodes = new Map(graph.nodes.map((node) => [node.id, node]));
  const colors = networkColors(graph.links, palette.mode);
  const origins = legendOrigins(graph.nodes);
  const height = graph.height + (origins.length ? origins.length * 22 + 12 : 0);
  return (
    <svg
      ref={diagram}
      xmlns="http://www.w3.org/2000/svg"
      width={graph.width}
      height={height}
      viewBox={`0 0 ${graph.width} ${height}`}
      fontFamily={typography.fontFamily}
      aria-label={title}
      data-testid="docker-topology-canvas"
      style={{ display: "block", width: graph.width * (zoom / 100), height: "auto" }}
    >
      <title>{title}</title>
      <rect width="100%" height="100%" fill={palette.background.default} />
      {graph.links.map((link) => {
        const focused = link.from === selected || link.to === selected;
        return (
          <Wire
            key={`${link.from}:${link.to}`}
            link={link}
            nodes={nodes}
            focused={focused}
            color={
              colors.get(link.network ?? "") ??
              (focused ? palette.primary.main : palette.text.secondary)
            }
          />
        );
      })}
      <Captions captions={graph.captions} />
      {graph.nodes.map((node) => (
        <Node
          key={node.id}
          node={node}
          selected={selected === node.id}
          onSelect={() => setSelected(selected === node.id ? undefined : node.id)}
        />
      ))}
      {origins.length > 0 && <ContainerLegend origins={origins} top={graph.height} />}
    </svg>
  );
}

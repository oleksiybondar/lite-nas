import { useLanguage } from "@lite-nas/language";
import DownloadOutlinedIcon from "@mui/icons-material/DownloadOutlined";
import { Alert, Button, Stack } from "@mui/material";
import { type ReactElement, type RefObject, useState } from "react";
import { downloadTopology } from "./topologyExport";

/** Downloads the diagram for the current inventory snapshot. */
export function TopologyExport({
  diagram,
  disabled,
  filename,
}: {
  diagram: RefObject<SVGSVGElement>;
  disabled: boolean;
  filename: string;
}): ReactElement {
  const { getLabel } = useLanguage();
  const [exporting, setExporting] = useState(false);
  const [failed, setFailed] = useState(false);

  /** Reports export failures locally without replacing the topology. */
  async function save(format: "png" | "svg"): Promise<void> {
    setFailed(false);
    setExporting(true);
    try {
      if (diagram.current) await downloadTopology(diagram.current, format, filename);
    } catch {
      setFailed(true);
    } finally {
      setExporting(false);
    }
  }

  return (
    <Stack spacing={1}>
      <Stack direction="row" gap={1} flexWrap="wrap" useFlexGap>
        {(["png", "svg"] as const).map((format) => (
          <Button
            key={format}
            variant="outlined"
            size="small"
            startIcon={<DownloadOutlinedIcon />}
            disabled={exporting || disabled}
            onClick={() => void save(format)}
            data-testid={`docker-topology-export-${format}`}
          >
            {getLabel(`docker.topologyExport${format.toUpperCase()}`)}
          </Button>
        ))}
      </Stack>
      {failed && <Alert severity="error">{getLabel("docker.topologyExportFailed")}</Alert>}
    </Stack>
  );
}

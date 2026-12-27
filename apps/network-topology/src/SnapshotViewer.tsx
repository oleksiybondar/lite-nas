import { LanguageSelector, useLanguage } from "@lite-nas/language";
import {
  NetworkTopology,
  type TopologySnapshot,
  topologySnapshotSchema,
} from "@lite-nas/network-topology";
import { Alert, Button, Stack, Typography } from "@mui/material";
import { type ReactElement, useRef, useState } from "react";

/** Opens a local JSON snapshot and displays it without sending it to a server. */
export function SnapshotViewer(): ReactElement {
  const { getLabel } = useLanguage();
  const input = useRef<HTMLInputElement>(null);
  const [snapshot, setSnapshot] = useState<TopologySnapshot>();
  const [failed, setFailed] = useState(false);
  const [loading, setLoading] = useState(false);
  const title = getLabel("docker.topologyViewer");

  /** Replaces the displayed snapshot after the selected file passes schema validation. */
  async function open(file: File): Promise<void> {
    setFailed(false);
    setLoading(true);
    try {
      const data: unknown = JSON.parse(await file.text());
      setSnapshot(topologySnapshotSchema.parse(data));
    } catch {
      setFailed(true);
    } finally {
      setLoading(false);
    }
  }

  return (
    <Stack component="main" spacing={2} sx={{ p: 2 }}>
      <Stack direction="row" gap={2} alignItems="center" flexWrap="wrap">
        <Typography variant="h4" component="h1">
          {title}
        </Typography>
        <LanguageSelector />
      </Stack>
      <Button
        variant="outlined"
        disabled={loading}
        onClick={() => input.current?.click()}
        sx={{ alignSelf: "start" }}
      >
        {getLabel("docker.topologyOpenSnapshot")}
      </Button>
      <input
        ref={input}
        hidden
        type="file"
        accept=".json,application/json"
        onChange={(event) => {
          const file = event.currentTarget.files?.[0];
          event.currentTarget.value = "";
          if (file) void open(file);
        }}
      />
      {failed && <Alert severity="error">{getLabel("docker.topologyInvalidSnapshot")}</Alert>}
      {snapshot ? (
        <NetworkTopology title={title} snapshot={snapshot} />
      ) : (
        <Typography color="text.secondary">{getLabel("docker.topologySnapshotHelp")}</Typography>
      )}
    </Stack>
  );
}

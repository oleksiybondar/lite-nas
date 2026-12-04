import { LanguageSelector, useLanguage } from "@lite-nas/language";
import {
  Card,
  CardActionArea,
  CardContent,
  Container,
  CssBaseline,
  Stack,
  Typography,
} from "@mui/material";
import type { View } from "./api";
import { Workspace } from "./Workspace";

/** Shows the selected settings page or a tile landing page at the standalone root. */
export function ManagementPage() {
  const { getLabel } = useLanguage();
  const view = managementView();
  return (
    <Container maxWidth={false} sx={{ py: 2 }}>
      <CssBaseline />
      <Stack spacing={3}>
        <Stack direction="row" justifyContent="space-between" alignItems="center" gap={2}>
          <Typography component="h1" variant="h4">
            {getLabel(`networkManagement.${view ?? "title"}`)}
          </Typography>
          <LanguageSelector />
        </Stack>
        {view ? <Workspace key={view} view={view} /> : <NetworkingTiles />}
      </Stack>
    </Container>
  );
}

/** Reads the standalone path without requiring an active navigation tab. */
function managementView(): View | undefined {
  const view = location.pathname.split("/").filter(Boolean).at(-1);
  return view === "routes" || view === "firewall" ? view : undefined;
}

const views: readonly View[] = ["routes", "firewall"];

/** Provides the same route and firewall entry points on the standalone landing page. */
function NetworkingTiles() {
  const { getLabel } = useLanguage();
  return (
    <Stack spacing={2}>
      <Typography>{getLabel("networkManagement.summary")}</Typography>
      <Stack direction={{ xs: "column", sm: "row" }} spacing={2}>
        {views.map((view) => (
          <Card key={view} variant="outlined" sx={{ flex: 1 }}>
            <CardActionArea href={`${import.meta.env.BASE_URL}${view}/`} sx={{ height: "100%" }}>
              <CardContent>
                <Typography component="h2" variant="h6">
                  {getLabel(`networkManagement.${view}`)}
                </Typography>
                <Typography color="text.secondary">
                  {getLabel(`networkManagement.${view}Description`)}
                </Typography>
              </CardContent>
            </CardActionArea>
          </Card>
        ))}
      </Stack>
    </Stack>
  );
}

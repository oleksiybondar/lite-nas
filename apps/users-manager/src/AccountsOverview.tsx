import { useLanguage } from "@lite-nas/language";
import AdminPanelSettingsOutlinedIcon from "@mui/icons-material/AdminPanelSettingsOutlined";
import GroupsIcon from "@mui/icons-material/Groups";
import PeopleAltIcon from "@mui/icons-material/PeopleAlt";
import { Box, Grid, Paper, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";

/** Links to each account inventory with a description of its purpose. */
export const AccountsOverview = (): ReactElement => {
  const { getLabel } = useLanguage();
  const cards = [
    { part: "users", label: "users", icon: <PeopleAltIcon /> },
    { part: "system-users", label: "systemUsers", icon: <AdminPanelSettingsOutlinedIcon /> },
    { part: "groups", label: "groups", icon: <GroupsIcon /> },
  ] as const;

  return (
    <Grid container spacing={2} data-testid="accounts-overview-card-list">
      {cards.map(({ part, label, icon }) => (
        <Grid key={part} size={{ xs: 12, sm: 6, md: 4 }}>
          <Box
            component="a"
            href={`/apps/users-manager/${part}/`}
            data-test-class="accounts-overview-card-link"
            data-test-name={part}
            sx={{
              color: "inherit",
              display: "block",
              height: "100%",
              textDecoration: "none",
              "&:focus-visible .AccountsOverview-surface": {
                outline: "2px solid",
                outlineColor: "primary.main",
                outlineOffset: 2,
              },
              "&:hover .AccountsOverview-surface": {
                borderColor: "primary.main",
                boxShadow: 4,
                transform: "translateY(-2px)",
              },
            }}
          >
            <Paper
              className="AccountsOverview-surface"
              data-test-class="accounts-overview-card"
              data-test-name={part}
              sx={{
                height: "100%",
                p: 3,
                transition: (theme) =>
                  theme.transitions.create(["border-color", "box-shadow", "transform"], {
                    duration: theme.transitions.duration.short,
                  }),
              }}
            >
              <Stack spacing={1.5}>
                <Stack alignItems="center" direction="row" spacing={1.25}>
                  <Box color="primary.main" flexShrink={0} lineHeight={0}>
                    {icon}
                  </Box>
                  <Typography variant="h2">{getLabel(`accounts.${label}`)}</Typography>
                </Stack>
                <Typography color="text.secondary" variant="body2">
                  {getLabel(`accounts.${label}Description`)}
                </Typography>
              </Stack>
            </Paper>
          </Box>
        </Grid>
      ))}
    </Grid>
  );
};

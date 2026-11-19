import { useRbac } from "@hooks/useRbac";
import { useLanguage } from "@lite-nas/language";
import { Alert, Stack, Typography } from "@mui/material";
import type { ReactElement } from "react";

/** Hosts the standalone USBGuard workflow for security users. */
export const USBDevicesPage = (): ReactElement => {
  const { requireSecurity } = useRbac();
  const { getLabel } = useLanguage();
  const title = getLabel("navigation.USBDevices");
  if (!requireSecurity())
    return <Alert severity="error">{getLabel("securityApps.forbidden")}</Alert>;
  return (
    <Stack spacing={2} data-testid="usb-devices-page">
      <Typography variant="h1" data-testid="usb-devices-title">
        {title}
      </Typography>
      <iframe
        title={title}
        src="/apps/usbguard/"
        data-testid="usbguard-frame"
        style={{ width: "100%", minHeight: "70vh", border: 0 }}
      />
    </Stack>
  );
};

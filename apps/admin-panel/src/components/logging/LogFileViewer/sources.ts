/** Selects a parser by exact host path. Optional integrations may have no file on this host. */
export const logFormats = {
  "/var/log/lite-nas/antivirus.log": "rfc5424",
  "/var/log/lite-nas/auth-service.log": "rfc5424",
  "/var/log/lite-nas/backup-restore.log": "rfc5424",
  "/var/log/lite-nas/disk-metrics.log": "rfc5424",
  "/var/log/lite-nas/docker-manager.log": "rfc5424",
  "/var/log/lite-nas/file-service.log": "rfc5424",
  "/var/log/lite-nas/journal-manager.log": "rfc5424",
  "/var/log/lite-nas/lite-nas-integrity.log": "rfc5424",
  "/var/log/lite-nas/log-analysis.log": "rfc5424",
  "/var/log/lite-nas/moments-captions.log": "rfc5424",
  "/var/log/lite-nas/moments-media-processor.log": "rfc5424",
  "/var/log/lite-nas/moments-translate.log": "rfc5424",
  "/var/log/lite-nas/moments-vectors.log": "rfc5424",
  "/var/log/lite-nas/moments.log": "rfc5424",
  "/var/log/lite-nas/mount-monitor.log": "rfc5424",
  "/var/log/lite-nas/nats-server.log": "nats",
  "/var/log/lite-nas/network-metrics-cli.log": "rfc5424",
  "/var/log/lite-nas/network-metrics.log": "rfc5424",
  "/var/log/lite-nas/network-security.log": "rfc5424",
  "/var/log/lite-nas/nginx-access.log": "nginxAccess",
  "/var/log/lite-nas/nginx-error.log": "nginxError",
  "/var/log/lite-nas/operational-safety-automation.log": "rfc5424",
  "/var/log/lite-nas/postfix.log": "syslog",
  "/var/log/lite-nas/process-metrics.log": "rfc5424",
  "/var/log/lite-nas/rbac-service.log": "rfc5424",
  "/var/log/lite-nas/resources-monitor.log": "rfc5424",
  "/var/log/lite-nas/security-automation-cli.log": "rfc5424",
  "/var/log/lite-nas/security-automation.log": "rfc5424",
  "/var/log/lite-nas/security-email-notifier.log": "rfc5424",
  "/var/log/lite-nas/security-logging-manager-cli.log": "rfc5424",
  "/var/log/lite-nas/security-logging-manager.log": "rfc5424",
  "/var/log/lite-nas/sensor-monitor.log": "rfc5424",
  "/var/log/lite-nas/service-metrics.log": "rfc5424",
  "/var/log/lite-nas/service-watchdog.log": "rfc5424",
  "/var/log/lite-nas/services-manager.log": "rfc5424",
  "/var/log/lite-nas/session-manager.log": "rfc5424",
  "/var/log/lite-nas/stream-service.log": "rfc5424",
  "/var/log/lite-nas/system-email-notifier.log": "rfc5424",
  "/var/log/lite-nas/system-logging-manager-cli.log": "rfc5424",
  "/var/log/lite-nas/system-logging-manager.log": "rfc5424",
  "/var/log/lite-nas/system-metrics-cli.log": "rfc5424",
  "/var/log/lite-nas/system-metrics.log": "rfc5424",
  "/var/log/lite-nas/system-service-monitor.log": "rfc5424",
  "/var/log/lite-nas/usb-manager.log": "rfc5424",
  "/var/log/lite-nas/users-manager.log": "rfc5424",
  "/var/log/lite-nas/web-gateway.log": "rfc5424",
  "/var/log/lite-nas/zfs-manager.log": "rfc5424",
  "/var/log/lite-nas/zfs-metrics-cli.log": "rfc5424",
  "/var/log/lite-nas/zfs-metrics.log": "rfc5424",
  "/var/log/auth.log": "syslog",
  "/var/log/cloudflared/cloudflared.log": "cloudflared",
  "/var/log/samba/log.smbd": "samba",
  // Optional per-service RFC 5424 exports provisioned by the host operator.
  "/var/log/lite-nas/nfs-server.log": "rfc5424",
  "/var/log/lite-nas/tailscaled.log": "rfc5424",
} as const;

/** A configured host path accepted by the viewer. */
export type LogPath = keyof typeof logFormats;

/** A format assigned to one or more catalog paths. */
export type LogFormat = (typeof logFormats)[LogPath];

/** Validates source selection before using it in a File Service request. */
export const isLogPath = (value: string): value is LogPath => Object.hasOwn(logFormats, value);

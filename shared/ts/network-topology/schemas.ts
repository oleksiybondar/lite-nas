import { z } from "zod";

/** A container endpoint may report a network name without an ID or assigned IP. */
export const topologyAttachmentSchema = z.object({
  network_id: z.string().optional(),
  name: z.string().min(1),
  ipv4: z.string().optional(),
  ipv6: z.string().optional(),
});

/** Minimum container information needed to render an inventory. */
export const topologyContainerSchema = z.object({
  id: z.string().min(1),
  names: z.array(z.string()),
  state: z.string().optional(),
  is_lite_nas: z.boolean().optional(),
  network_mode: z.string().optional(),
  networks: z.array(topologyAttachmentSchema).optional(),
});

/** A bridge or other network, optionally backed by a host interface. */
export const topologyNetworkSchema = z.object({
  id: z.string().min(1),
  name: z.string().min(1),
  driver: z.string(),
  subnets: z.array(z.string()).optional(),
  host_interface: z.string().optional(),
});

/** A host interface may carry addresses or be attached to a Linux bridge. */
export const topologyHostInterfaceSchema = z.object({
  name: z.string().min(1),
  addresses: z.array(z.string()).optional(),
  master: z.string().optional(),
});

/** Validates the portable JSON document accepted by the standalone viewer. */
export const topologySnapshotSchema = z.object({
  containers: z.array(topologyContainerSchema),
  networks: z.array(topologyNetworkSchema),
  host_interfaces: z.array(topologyHostInterfaceSchema).optional(),
  host_name: z.string().min(1).optional(),
});

/** Container input for a portable topology snapshot. */
export type TopologyContainer = z.infer<typeof topologyContainerSchema>;
/** Network input for a portable topology snapshot. */
export type TopologyNetwork = z.infer<typeof topologyNetworkSchema>;
/** Network attachment input for a portable topology snapshot. */
export type TopologyAttachment = z.infer<typeof topologyAttachmentSchema>;
/** Host interface input for a portable topology snapshot. */
export type TopologyHostInterface = z.infer<typeof topologyHostInterfaceSchema>;
/** The input shared by the standalone viewer and embedded apps. */
export type TopologySnapshot = z.infer<typeof topologySnapshotSchema>;

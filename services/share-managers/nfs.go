package sharemanagers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	nfs "lite-nas/shared/contracts/nfsmanager"
)

// ganeshaExports is the host-backed include with manager-owned exports.
const ganeshaExports = "/var/lib/lite-nas/nfs/exports.conf"

const nfsMetadataPrefix = "# LiteNAS export "

// RunNFS serves the NFSv4 management process under its dedicated Unix identity.
func RunNFS() {
	managerMain("nfs-manager", registerNFS)
}

// registerNFS binds the export inventory and creation operations.
func registerNFS(p *pipeline, roots []string) error {
	hostRoot := os.Getenv("SHARE_ROOT")
	if err := registerRPC(p, nfs.ListSubject, func(r nfs.ListRequest) string { return r.AccessToken }, func(_ context.Context, _ nfs.ListRequest) (any, error) {
		_, exports, err := readNFSExports()
		for index := range exports {
			exports[index].Path = displayShareSource(exports[index].Path)
		}
		return nfs.ListResponse{Exports: exports, Roots: roots, HostRoot: hostRoot, SourceBrowser: sourceBrokerAvailable()}, err
	}); err != nil {
		return err
	}
	return registerRPC(p, nfs.CreateExportSubject, func(r nfs.CreateExportRequest) string { return r.AccessToken }, func(ctx context.Context, r nfs.CreateExportRequest) (any, error) {
		source, err := prepareShareSource(ctx, r.Export.Path, hostRoot, p.protectedPaths)
		if errors.Is(err, errProtectedShareDirectory) {
			p.log.Warn("security_audit event=protected_share_directory", "subject", nfs.CreateExportSubject)
			return nfs.ActionResponse{ProtectedDirectory: true}, nil
		}
		if err == nil {
			r.Export.Path = source.path
			err = createNFSExport(ctx, source.roots(roots), r.Export)
			if err != nil {
				if rollbackErr := source.rollback(ctx); rollbackErr != nil {
					p.log.Error("could not roll back share source attachment", "error", rollbackErr)
				}
			}
		}
		if errors.Is(err, errShareDirectory) {
			p.log.Error("sharing operation failed", "subject", nfs.CreateExportSubject, "error", err)
			return nfs.ActionResponse{InvalidDirectory: true}, nil
		}
		return nfs.ActionResponse{Completed: err == nil}, err
	})
}

// readNFSExports reads the persisted include and inventories its managed exports.
func readNFSExports() ([]byte, []nfs.Export, error) {
	data, err := os.ReadFile(ganeshaExports)
	exports := []nfs.Export{}
	if err != nil {
		return nil, nil, errors.New("managed NFS exports cannot be read")
	}
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		fields, ok := bytes.CutPrefix(line, []byte(nfsMetadataPrefix))
		if !ok {
			continue
		}
		var export nfs.Export
		if err := json.Unmarshal(fields, &export); err != nil {
			return nil, nil, errors.New("managed NFS export metadata is invalid")
		}
		if export.Clients == nil {
			export.Clients = []string{}
		}
		exports = append(exports, export)
	}
	return data, exports, nil
}

// createNFSExport persists a root-squashed NFSv4 export and activates it through the private bus.
func createNFSExport(ctx context.Context, roots []string, export nfs.Export) error {
	if err := allowedPath(export.Path, roots); err != nil {
		return err
	}
	if !pathOperand.MatchString(export.Pseudo) || filepath.Clean(export.Pseudo) != export.Pseudo || strings.Contains(export.Pseudo, " ") {
		return errors.New("invalid NFS client path")
	}
	for _, client := range export.Clients {
		ip, ipErr := netip.ParseAddr(client)
		prefix, prefixErr := netip.ParsePrefix(client)
		if (ipErr != nil || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast()) &&
			(prefixErr != nil || prefix.Bits() == 0 || prefix != prefix.Masked() || prefix.Addr().IsMulticast()) {
			return errors.New("NFS clients must be explicit IP addresses or CIDR networks")
		}
	}
	old, exports, err := readNFSExports()
	if err != nil {
		return err
	}
	for _, current := range exports {
		if current.Pseudo == export.Pseudo {
			return errors.New("NFS client path is already exported")
		}
	}
	id := 10000 + len(exports)
	if id > 65535 {
		return errors.New("managed NFS export IDs exhausted")
	}
	next, err := appendNFSExport(old, id, export)
	if err != nil {
		return err
	}
	if err := writeNFSExports(next); err != nil {
		return err
	}
	selector := fmt.Sprintf("string:EXPORT(Export_Id=%d)", id)
	command := exec.CommandContext(ctx, "/usr/bin/dbus-send", "--bus=unix:path=/run/ganesha/management.sock", "--print-reply", "--reply-timeout=5000", "--dest=org.ganesha.nfsd",
		"/org/ganesha/nfsd/ExportMgr", "org.ganesha.nfsd.exportmgr.AddExport", "string:"+ganeshaExports, selector)
	output, err := command.Output()
	if err != nil || !bytes.Contains(output, []byte(`string "1 exports added"`)) {
		if restoreErr := writeNFSExports(old); restoreErr != nil {
			return errors.Join(errors.New("Ganesha export activation failed"), restoreErr)
		}
		return errors.New("Ganesha export activation failed")
	}
	return nil
}

// appendNFSExport renders a validated export. An explicit allowlist denies
// unmatched clients at the export level and grants access inside its CLIENT block.
func appendNFSExport(previous []byte, id int, export nfs.Export) ([]byte, error) {
	if export.Clients == nil {
		export.Clients = []string{}
	}
	metadata, err := json.Marshal(export)
	if err != nil {
		return nil, errors.New("NFS export metadata cannot be encoded")
	}
	access := "RW"
	if export.ReadOnly {
		access = "RO"
	}
	next := bytes.NewBuffer(append([]byte(nil), previous...))
	fmt.Fprintf(next, "\n%s%s\nEXPORT {\n Export_Id = %d;\n Path = \"%s\";\n Pseudo = \"%s\";\n Protocols = 4;\n Transports = TCP;\n SecType = sys;\n Squash = root_squash;\n",
		nfsMetadataPrefix, metadata, id, export.Path, export.Pseudo)
	if len(export.Clients) == 0 {
		fmt.Fprintf(next, " Access_Type = %s;\n", access)
	} else {
		fmt.Fprintf(next, " Access_Type = None;\n CLIENT { Clients = %s; Access_Type = %s; }\n", strings.Join(export.Clients, ", "), access)
	}
	next.WriteString(" FSAL { Name = VFS; }\n}\n")
	return next.Bytes(), nil
}

// writeNFSExports atomically replaces the manager-owned include on its mounted directory.
func writeNFSExports(data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(ganeshaExports), ".exports-*")
	if err != nil {
		return errors.New("cannot stage NFS exports")
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	if errors.Join(writeErr, syncErr, closeErr) != nil {
		return errors.New("cannot stage NFS exports")
	}
	if err := os.Rename(file.Name(), ganeshaExports); err != nil {
		return errors.New("cannot install NFS exports")
	}
	return nil
}
